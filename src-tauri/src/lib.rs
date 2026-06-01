// Learn more about Tauri commands at https://tauri.app/develop/calling-rust/

use base64::Engine;
use chrono::Utc;
use rusqlite::Connection;
use serde::{Deserialize, Serialize};
use sha1::{Digest, Sha1};
use std::collections::HashMap;
use std::io::{Read, Write};
use std::path::{Path, PathBuf};
use std::process::Command;
use zip::write::{FileOptions, FullFileOptions};
use zip::{AesMode, CompressionMethod, ZipWriter};
use tauri::menu::{Menu, MenuItem, PredefinedMenuItem, Submenu};
use tauri::{Emitter, Manager};

#[derive(Debug, Serialize, Deserialize, Clone)]
struct ModelProvider {
    api_key: String,
    base_url: String,
    opus_model: String,
    sonnet_model: String,
    haiku_model: String,
}

#[derive(Debug, Serialize, Deserialize, Clone)]
struct CosConfig {
    secret_id: String,
    secret_key: String,
    bucket: String,
    region: String,
    #[serde(default)]
    prefix: Option<String>,
}

#[derive(Debug, Serialize, Deserialize, Clone)]
struct DailyActivity {
    date: String,
    #[serde(rename(serialize = "message_count", deserialize = "messageCount"))]
    message_count: i64,
    #[serde(rename(serialize = "session_count", deserialize = "sessionCount"))]
    session_count: i64,
    #[serde(rename(serialize = "tool_call_count", deserialize = "toolCallCount"))]
    tool_call_count: i64,
}

#[derive(Debug, Serialize, Deserialize, Clone)]
struct DailyModelTokens {
    date: String,
    #[serde(rename(serialize = "tokens_by_model", deserialize = "tokensByModel"))]
    tokens_by_model: HashMap<String, i64>,
}

#[derive(Debug, Serialize, Deserialize, Clone)]
struct StatsCache {
    #[serde(default)]
    version: Option<i64>,
    #[serde(default, rename(serialize = "last_computed_date", deserialize = "lastComputedDate"))]
    last_computed_date: Option<String>,
    #[serde(default, rename(serialize = "daily_activity", deserialize = "dailyActivity"))]
    daily_activity: Vec<DailyActivity>,
    #[serde(default, rename(serialize = "daily_model_tokens", deserialize = "dailyModelTokens"))]
    daily_model_tokens: Vec<DailyModelTokens>,
}

#[derive(Debug, Serialize, Deserialize, Clone)]
struct UploadedFile {
    id: i64,
    name: String,
    size: i64,
    url: String,
    upload_time: String,
}

#[tauri::command]
fn save_image(base64_data: &str, path: &str) -> Result<String, String> {
    let data = base64::engine::general_purpose::STANDARD
        .decode(base64_data)
        .map_err(|e| format!("Base64 解码失败: {}", e))?;
    std::fs::write(path, data).map_err(|e| format!("写入文件失败: {}", e))?;
    Ok("success".to_string())
}

#[tauri::command]
fn fix_video(input: &str, output: &str) -> String {
    let input_path = Path::new(input).to_str().unwrap();
    let output_path = Path::new(output).to_str().unwrap();
    let result = Command::new("ffmpeg")
        .args(["-y", "-i", input_path, "-c", "copy", output_path])
        .output()
        .unwrap();
    let exit_code = result.status.code().unwrap();
    if exit_code != 0 {
        let msg = String::from_utf8_lossy(&result.stderr).to_string();
        println!("failure: convert {} to {}, err: {}", input, output, msg);
    } else {
        println!("success: convert {} to {}", input, output);
    }
    if exit_code != 0 {
        return "failure".to_string();
    }
    "success".to_string()
}

fn get_nezha_config_dir() -> Result<PathBuf, String> {
    let home = dirs::home_dir().ok_or("无法获取用户 HOME 目录")?;
    let config_dir = home.join(".x-nezha");
    if !config_dir.exists() {
        std::fs::create_dir_all(&config_dir).map_err(|e| format!("创建配置目录失败: {}", e))?;
    }
    Ok(config_dir)
}

fn get_cc_model_providers_path() -> Result<PathBuf, String> {
    let config_dir = get_nezha_config_dir()?;
    Ok(config_dir.join("cc_model_providers.json"))
}

#[tauri::command]
fn read_cc_model_providers() -> Result<HashMap<String, ModelProvider>, String> {
    let path = get_cc_model_providers_path()?;
    if !path.exists() {
        let empty: HashMap<String, ModelProvider> = HashMap::new();
        let json =
            serde_json::to_string_pretty(&empty).map_err(|e| format!("序列化失败: {}", e))?;
        std::fs::write(&path, json).map_err(|e| format!("创建配置文件失败: {}", e))?;
        return Ok(empty);
    }
    let content = std::fs::read_to_string(&path).map_err(|e| format!("读取配置文件失败: {}", e))?;
    let providers: HashMap<String, ModelProvider> =
        serde_json::from_str(&content).map_err(|e| format!("解析配置文件失败: {}", e))?;
    Ok(providers)
}

#[tauri::command]
fn save_cc_model_providers(providers: HashMap<String, ModelProvider>) -> Result<String, String> {
    let path = get_cc_model_providers_path()?;
    let json =
        serde_json::to_string_pretty(&providers).map_err(|e| format!("序列化失败: {}", e))?;
    std::fs::write(&path, json).map_err(|e| format!("写入配置文件失败: {}", e))?;
    Ok("success".to_string())
}

#[tauri::command]
fn switch_cc_model_provider(provider_id: String) -> Result<String, String> {
    let providers = read_cc_model_providers()?;
    let provider = providers
        .get(&provider_id)
        .ok_or(format!("未找到模型提供商: {}", provider_id))?;

    let home = dirs::home_dir().ok_or("无法获取用户 HOME 目录")?;
    let claude_dir = home.join(".claude");
    if !claude_dir.exists() {
        std::fs::create_dir_all(&claude_dir)
            .map_err(|e| format!("创建 .claude 目录失败: {}", e))?;
    }
    let settings_path = claude_dir.join("settings.json");

    let mut settings: serde_json::Value = if settings_path.exists() {
        let content = std::fs::read_to_string(&settings_path)
            .map_err(|e| format!("读取 settings.json 失败: {}", e))?;
        serde_json::from_str(&content).map_err(|e| format!("解析 settings.json 失败: {}", e))?
    } else {
        serde_json::json!({})
    };

    let env = settings
        .get_mut("env")
        .and_then(|e| e.as_object_mut())
        .ok_or("settings.json 中未找到 env 对象")?;

    env.insert(
        "ANTHROPIC_AUTH_TOKEN".to_string(),
        serde_json::Value::String(provider.api_key.clone()),
    );
    env.insert(
        "ANTHROPIC_BASE_URL".to_string(),
        serde_json::Value::String(provider.base_url.clone()),
    );
    env.insert(
        "ANTHROPIC_MODEL".to_string(),
        serde_json::Value::String(provider.opus_model.clone()),
    );
    env.insert(
        "ANTHROPIC_DEFAULT_OPUS_MODEL".to_string(),
        serde_json::Value::String(provider.opus_model.clone()),
    );
    env.insert(
        "ANTHROPIC_DEFAULT_SONNET_MODEL".to_string(),
        serde_json::Value::String(provider.sonnet_model.clone()),
    );
    env.insert(
        "ANTHROPIC_DEFAULT_HAIKU_MODEL".to_string(),
        serde_json::Value::String(provider.haiku_model.clone()),
    );

    let json = serde_json::to_string_pretty(&settings)
        .map_err(|e| format!("序列化 settings.json 失败: {}", e))?;
    std::fs::write(&settings_path, json).map_err(|e| format!("写入 settings.json 失败: {}", e))?;

    Ok(format!("已切换到模型提供商: {}", provider_id))
}

#[tauri::command]
fn get_current_cc_model_provider() -> Result<Option<String>, String> {
    let providers = read_cc_model_providers()?;
    let home = dirs::home_dir().ok_or("无法获取用户 HOME 目录")?;
    let settings_path = home.join(".claude").join("settings.json");
    if !settings_path.exists() {
        return Ok(None);
    }
    let content = std::fs::read_to_string(&settings_path)
        .map_err(|e| format!("读取 settings.json 失败: {}", e))?;
    let settings: serde_json::Value =
        serde_json::from_str(&content).map_err(|e| format!("解析 settings.json 失败: {}", e))?;
    let base_url = settings
        .get("env")
        .and_then(|e| e.get("ANTHROPIC_BASE_URL"))
        .and_then(|v| v.as_str())
        .unwrap_or("")
        .to_string();
    for (id, provider) in &providers {
        if provider.base_url == base_url {
            return Ok(Some(id.clone()));
        }
    }
    Ok(None)
}

fn get_db_path() -> Result<PathBuf, String> {
    let config_dir = get_nezha_config_dir()?;
    let db_dir = config_dir.join("db");
    if !db_dir.exists() {
        std::fs::create_dir_all(&db_dir).map_err(|e| format!("创建数据库目录失败: {}", e))?;
    }
    Ok(db_dir.join("fileshare.db"))
}

fn init_db(conn: &Connection) -> Result<(), String> {
    conn.execute_batch(
        "CREATE TABLE IF NOT EXISTS files (
            id INTEGER PRIMARY KEY AUTOINCREMENT,
            name TEXT NOT NULL,
            size INTEGER NOT NULL,
            url TEXT NOT NULL,
            upload_time TEXT NOT NULL
        );",
    )
    .map_err(|e| format!("创建数据表失败: {}", e))?;
    Ok(())
}

fn read_cos_config() -> Result<CosConfig, String> {
    let config_path = get_nezha_config_dir()?.join("fileshare-cos.json");
    if !config_path.exists() {
        return Err("未找到 COS 配置文件 ~/.x-nezha/fileshare-cos.json".to_string());
    }
    let content =
        std::fs::read_to_string(&config_path).map_err(|e| format!("读取 COS 配置失败: {}", e))?;
    serde_json::from_str(&content).map_err(|e| format!("解析 COS 配置失败: {}", e))
}

fn cos_hmac_sha1(key: &[u8], data: &[u8]) -> [u8; 20] {
    let mut ipad = [0x36u8; 64];
    let mut opad = [0x5cu8; 64];
    for (i, &b) in key.iter().enumerate().take(64) {
        ipad[i] ^= b;
        opad[i] ^= b;
    }
    let mut inner = Sha1::new();
    inner.update(&ipad);
    inner.update(data);
    let inner_hash = inner.finalize();

    let mut outer = Sha1::new();
    outer.update(&opad);
    outer.update(&inner_hash);
    let result = outer.finalize();

    let mut out = [0u8; 20];
    out.copy_from_slice(&result);
    out
}

fn cos_sign(
    secret_id: &str,
    secret_key: &str,
    method: &str,
    path: &str,
    headers: &HashMap<String, String>,
    params: &HashMap<String, String>,
    start_time: i64,
    end_time: i64,
) -> String {
    let key_time = format!("{};{}", start_time, end_time);
    let sign_key = {
        let mut result = [0u8; 20];
        result.copy_from_slice(&cos_hmac_sha1(secret_key.as_bytes(), key_time.as_bytes()));
        hex_encode(&result)
    };

    let mut header_keys: Vec<&str> = headers.keys().map(|s| s.as_str()).collect();
    header_keys.sort();
    let header_list = header_keys.join(";");
    let http_string = format!(
        "{}\n{}\n{}\n{}\n",
        method,
        path,
        params
            .iter()
            .map(|(k, v)| format!("{}={}", k, v))
            .collect::<Vec<_>>()
            .join("&"),
        header_keys
            .iter()
            .map(|k| format!("{}={}", k, headers[*k].as_str()))
            .collect::<Vec<_>>()
            .join("&")
    );

    let mut sha = Sha1::new();
    sha.update(http_string.as_bytes());
    let http_string_sha1 = hex_encode(&sha.finalize());

    let string_to_sign = format!("sha1\n{}\n{}\n", key_time, http_string_sha1);
    let signature = {
        let mut result = [0u8; 20];
        result.copy_from_slice(&cos_hmac_sha1(sign_key.as_bytes(), string_to_sign.as_bytes()));
        hex_encode(&result)
    };

    let mut param_keys: Vec<&str> = params.keys().map(|s| s.as_str()).collect();
    param_keys.sort();
    format!(
        "q-sign-algorithm=sha1&q-ak={}&q-sign-time={}&q-key-time={}&q-header-list={}&q-url-param-list={}&q-signature={}",
        secret_id, key_time, key_time, header_list, param_keys.join(";"), signature
    )
}

fn hex_encode(bytes: &[u8]) -> String {
    bytes.iter().map(|b| format!("{:02x}", b)).collect()
}

#[tauri::command]
async fn upload_file_to_cos(file_path: String) -> Result<UploadedFile, String> {
    let config = read_cos_config()?;
    let path = Path::new(&file_path);
    let file_name = path
        .file_name()
        .and_then(|n| n.to_str())
        .ok_or("无法获取文件名")?
        .to_string();
    let metadata =
        std::fs::metadata(&file_path).map_err(|e| format!("读取文件信息失败: {}", e))?;
    let file_size = metadata.len() as i64;
    let file_data =
        std::fs::read(&file_path).map_err(|e| format!("读取文件失败: {}", e))?;

    let now = Utc::now().timestamp();
    let end_time = now + 86400;
    let object_key = match &config.prefix {
        Some(p) if !p.is_empty() => format!("{}/{}", p.trim_end_matches('/'), file_name),
        _ => file_name.clone(),
    };
    let cos_path = format!("/{}", object_key);
    let host = format!("{}.cos.{}.myqcloud.com", config.bucket, config.region);

    let mut headers = HashMap::new();
    headers.insert("host".to_string(), host.clone());
    headers.insert("x-cos-acl".to_string(), "default".to_string());

    let params = HashMap::new();
    let authorization = cos_sign(
        &config.secret_id,
        &config.secret_key,
        "put",
        &cos_path,
        &headers,
        &params,
        now,
        end_time,
    );

    let url = format!("https://{}{}", host, cos_path);
    let client = reqwest::Client::new();
    let resp = client
        .put(&url)
        .header("Host", &host)
        .header("Authorization", &authorization)
        .header("x-cos-acl", "default")
        .body(file_data)
        .send()
        .await
        .map_err(|e| format!("上传请求失败: {}", e))?;

    if !resp.status().is_success() {
        let status = resp.status().as_u16();
        let body = resp.text().await.unwrap_or_default();
        return Err(format!("上传失败 HTTP {}: {}", status, body));
    }

    let file_url = format!(
        "https://{}.cos.{}.myqcloud.com/{}",
        config.bucket, config.region, object_key
    );

    let db_path = get_db_path()?;
    let conn = Connection::open(&db_path).map_err(|e| format!("打开数据库失败: {}", e))?;
    init_db(&conn)?;
    conn.execute(
        "INSERT INTO files (name, size, url, upload_time) VALUES (?1, ?2, ?3, ?4)",
        rusqlite::params![file_name, file_size, file_url, Utc::now().to_rfc3339()],
    )
    .map_err(|e| format!("写入数据库失败: {}", e))?;
    let id = conn.last_insert_rowid();

    Ok(UploadedFile {
        id,
        name: file_name,
        size: file_size,
        url: file_url,
        upload_time: Utc::now().to_rfc3339(),
    })
}

#[tauri::command]
fn list_uploaded_files() -> Result<Vec<UploadedFile>, String> {
    let db_path = get_db_path()?;
    if !db_path.exists() {
        return Ok(vec![]);
    }
    let conn = Connection::open(&db_path).map_err(|e| format!("打开数据库失败: {}", e))?;
    init_db(&conn)?;
    let mut stmt = conn
        .prepare("SELECT id, name, size, url, upload_time FROM files ORDER BY id DESC")
        .map_err(|e| format!("查询失败: {}", e))?;
    let files = stmt
        .query_map([], |row| {
            Ok(UploadedFile {
                id: row.get(0)?,
                name: row.get(1)?,
                size: row.get(2)?,
                url: row.get(3)?,
                upload_time: row.get(4)?,
            })
        })
        .map_err(|e| format!("查询失败: {}", e))?
        .filter_map(|r| r.ok())
        .collect();
    Ok(files)
}

#[tauri::command]
async fn delete_uploaded_file(file_id: i64) -> Result<String, String> {
    let config = read_cos_config()?;
    let db_path = get_db_path()?;
    let conn = Connection::open(&db_path).map_err(|e| format!("打开数据库失败: {}", e))?;
    init_db(&conn)?;

    let file_url: String = conn
        .query_row(
            "SELECT url FROM files WHERE id = ?1",
            rusqlite::params![file_id],
            |row| row.get(0),
        )
        .map_err(|_| "未找到该文件记录".to_string())?;

    let prefix = format!(
        "https://{}.cos.{}.myqcloud.com/",
        config.bucket, config.region
    );
    let object_key = file_url
        .strip_prefix(&prefix)
        .ok_or("无法解析文件 URL")?;
    let cos_path = format!("/{}", object_key);
    let host = format!("{}.cos.{}.myqcloud.com", config.bucket, config.region);

    let now = Utc::now().timestamp();
    let end_time = now + 86400;
    let mut headers = HashMap::new();
    headers.insert("host".to_string(), host.clone());
    let params = HashMap::new();
    let authorization = cos_sign(
        &config.secret_id,
        &config.secret_key,
        "delete",
        &cos_path,
        &headers,
        &params,
        now,
        end_time,
    );

    let url = format!("https://{}{}", host, cos_path);
    let client = reqwest::Client::new();
    let resp = client
        .delete(&url)
        .header("Host", &host)
        .header("Authorization", &authorization)
        .send()
        .await
        .map_err(|e| format!("删除请求失败: {}", e))?;

    if !resp.status().is_success() {
        let status = resp.status().as_u16();
        let body = resp.text().await.unwrap_or_default();
        return Err(format!("删除失败 HTTP {}: {}", status, body));
    }

    conn.execute("DELETE FROM files WHERE id = ?1", rusqlite::params![file_id])
        .map_err(|e| format!("删除数据库记录失败: {}", e))?;

    Ok("success".to_string())
}

#[tauri::command]
fn read_stats_cache() -> Result<StatsCache, String> {
    let home = dirs::home_dir().ok_or("无法获取用户 HOME 目录")?;
    let path = home.join(".claude").join("stats-cache.json");
    if !path.exists() {
        return Ok(StatsCache {
            version: None,
            last_computed_date: None,
            daily_activity: vec![],
            daily_model_tokens: vec![],
        });
    }
    let content =
        std::fs::read_to_string(&path).map_err(|e| format!("读取 stats-cache.json 失败: {}", e))?;
    serde_json::from_str(&content).map_err(|e| format!("解析 stats-cache.json 失败: {}", e))
}

#[tauri::command]
fn detect_7z() -> bool {
    let result = if cfg!(target_os = "windows") {
        Command::new("where").arg("7z").output()
    } else {
        Command::new("which").arg("7z").output()
    };
    result.map(|o| o.status.success()).unwrap_or(false)
}

fn compress_with_7z(source: &str, output: &str, password: &str) -> Result<String, String> {
    let mut cmd = Command::new("7z");
    cmd.arg("a");
    if !password.is_empty() {
        cmd.arg(format!("-p{}", password)).arg("-mhe=on");
    }
    cmd.arg(output).arg(source);
    let result = cmd.output().map_err(|e| format!("执行 7z 失败: {}", e))?;
    if !result.status.success() {
        return Err(String::from_utf8_lossy(&result.stderr).to_string());
    }
    Ok("success".to_string())
}

fn compress_with_zip(source: &str, output: &str, password: &str) -> Result<String, String> {
    let source_path = Path::new(source);
    let output_file =
        std::fs::File::create(output).map_err(|e| format!("创建输出文件失败: {}", e))?;
    let mut zip = ZipWriter::new(output_file);

    if source_path.is_file() {
        add_file_to_zip(&mut zip, source_path, source_path, password)?;
    } else {
        add_dir_to_zip(&mut zip, source_path, source_path, password)?;
    }

    zip.finish().map_err(|e| format!("完成压缩失败: {}", e))?;
    Ok("success".to_string())
}

fn add_file_to_zip(
    zip: &mut ZipWriter<std::fs::File>,
    path: &Path,
    base: &Path,
    password: &str,
) -> Result<(), String> {
    let name = path
        .strip_prefix(base.parent().unwrap_or(base))
        .unwrap_or(path)
        .to_str()
        .ok_or("路径包含非 UTF-8 字符")?;
    let mut file = std::fs::File::open(path).map_err(|e| format!("打开文件失败: {}", e))?;
    let mut buffer = Vec::new();
    file.read_to_end(&mut buffer)
        .map_err(|e| format!("读取文件失败: {}", e))?;
    let mut options = FullFileOptions::default().compression_method(CompressionMethod::Deflated);
    if !password.is_empty() {
        options = options.with_aes_encryption(AesMode::Aes256, password);
    }
    zip.start_file(name, options)
        .map_err(|e| format!("创建压缩文件失败: {}", e))?;
    zip.write_all(&buffer)
        .map_err(|e| format!("写入压缩包失败: {}", e))?;
    Ok(())
}

fn add_dir_to_zip(
    zip: &mut ZipWriter<std::fs::File>,
    dir: &Path,
    base: &Path,
    password: &str,
) -> Result<(), String> {
    for entry in std::fs::read_dir(dir).map_err(|e| format!("读取目录失败: {}", e))? {
        let entry = entry.map_err(|e| format!("读取目录项失败: {}", e))?;
        let path = entry.path();
        let relative = path
            .strip_prefix(base)
            .map_err(|e| format!("路径处理失败: {}", e))?;
        let relative_str = relative.to_str().ok_or("路径包含非 UTF-8 字符")?;

        if path.is_dir() {
            let dir_name = if relative_str.is_empty() {
                ".".to_string()
            } else {
                format!("{}/", relative_str)
            };
            zip.add_directory(dir_name, FileOptions::<()>::default())
                .map_err(|e| format!("创建压缩目录失败: {}", e))?;
            add_dir_to_zip(zip, &path, base, password)?;
        } else {
            let mut file =
                std::fs::File::open(&path).map_err(|e| format!("打开文件失败: {}", e))?;
            let mut buffer = Vec::new();
            file.read_to_end(&mut buffer)
                .map_err(|e| format!("读取文件失败: {}", e))?;

            let mut options = FullFileOptions::default()
                .compression_method(CompressionMethod::Deflated);
            if !password.is_empty() {
                options = options.with_aes_encryption(AesMode::Aes256, password);
            }
            zip.start_file(relative_str, options)
                .map_err(|e| format!("创建压缩文件失败: {}", e))?;
            zip.write_all(&buffer)
                .map_err(|e| format!("写入压缩包失败: {}", e))?;
        }
    }
    Ok(())
}

#[tauri::command]
async fn compress_folder(
    source: String,
    output: String,
    password: String,
    use_7z: bool,
) -> Result<String, String> {
    tauri::async_runtime::spawn_blocking(move || {
        if use_7z {
            compress_with_7z(&source, &output, &password)
        } else {
            compress_with_zip(&source, &output, &password)
        }
    })
    .await
    .map_err(|e| format!("压缩任务失败: {}", e))?
}

#[tauri::command]
fn open_folder(path: String) -> Result<String, String> {
    let result = if cfg!(target_os = "macos") {
        Command::new("open").arg(&path).output()
    } else if cfg!(target_os = "windows") {
        Command::new("explorer").arg(&path).output()
    } else {
        Command::new("xdg-open").arg(&path).output()
    };
    result.map_err(|e| format!("打开文件夹失败: {}", e))?;
    Ok("success".to_string())
}

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .plugin(tauri_plugin_os::init())
        .plugin(tauri_plugin_dialog::init())
        .plugin(tauri_plugin_opener::init())
        .plugin(tauri_plugin_clipboard_manager::init())
        .invoke_handler(tauri::generate_handler![
            fix_video,
            save_image,
            read_cc_model_providers,
            save_cc_model_providers,
            switch_cc_model_provider,
            get_current_cc_model_provider,
            upload_file_to_cos,
            list_uploaded_files,
            delete_uploaded_file,
            read_stats_cache,
            detect_7z,
            compress_folder,
            open_folder,
        ])
        .setup(|app| {
            let help_guide_item = MenuItem::with_id(app, "help-guide", "使用指南", true, None::<&str>)?;

            let help_menu = Submenu::with_items(app, "帮助", true, &[
                &help_guide_item,
            ])?;

            let edit_menu = Submenu::with_items(app, "编辑", true, &[
                &PredefinedMenuItem::undo(app, None)?,
                &PredefinedMenuItem::redo(app, None)?,
                &PredefinedMenuItem::separator(app)?,
                &PredefinedMenuItem::cut(app, None)?,
                &PredefinedMenuItem::copy(app, None)?,
                &PredefinedMenuItem::paste(app, None)?,
                &PredefinedMenuItem::select_all(app, None)?,
            ])?;

            let menu = Menu::with_items(app, &[
                &edit_menu,
                &help_menu,
            ])?;

            app.set_menu(menu)?;

            Ok(())
        })
        .on_menu_event(|app, event| {
            if event.id() == "help-guide" {
                println!("Menu event: help-guide clicked");
                // 获取所有窗口，向第一个窗口发送事件
                let windows = app.webview_windows();
                if let Some((_, window)) = windows.iter().next() {
                    println!("Emitting show-user-guide event to window");
                    let _ = window.emit("show-user-guide", ());
                } else {
                    println!("No windows found");
                }
            }
        })
        .run(tauri::generate_context!())
        .expect("error while running tauri application");
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::fs;

    #[test]
    fn test_read_cc_model_providers_with_valid_config() {
        // Create a temp dir and config file
        let temp_dir = std::env::temp_dir().join("nezha_test_providers");
        let _ = fs::create_dir_all(&temp_dir);
        let config_path = temp_dir.join("cc_model_providers.json");

        let config_content = r#"{
  "zhipu": {
    "api_key": "test-key",
    "base_url": "https://open.bigmodel.cn/api/anthropic",
    "opus_model": "glm-5.1",
    "sonnet_model": "glm-5-turbo",
    "haiku_model": "glm-4.5-air"
  }
}"#;
        fs::write(&config_path, config_content).unwrap();

        let content = fs::read_to_string(&config_path).unwrap();
        let providers: HashMap<String, ModelProvider> = serde_json::from_str(&content).unwrap();

        assert!(providers.contains_key("zhipu"));
        let zhipu = &providers["zhipu"];
        assert_eq!(zhipu.api_key, "test-key");
        assert_eq!(zhipu.base_url, "https://open.bigmodel.cn/api/anthropic");
        assert_eq!(zhipu.opus_model, "glm-5.1");
        assert_eq!(zhipu.sonnet_model, "glm-5-turbo");
        assert_eq!(zhipu.haiku_model, "glm-4.5-air");

        // Cleanup
        let _ = fs::remove_dir_all(&temp_dir);
    }

    #[test]
    fn test_switch_model_provider_updates_settings() {
        // Create a temp dir structure
        let temp_dir = std::env::temp_dir().join("nezha_test_switch");
        let _ = fs::create_dir_all(&temp_dir);

        // Create providers config
        let providers_path = temp_dir.join("cc_model_providers.json");
        let providers_content = r#"{
  "test_provider": {
    "api_key": "my-api-key",
    "base_url": "https://api.test.com/anthropic",
    "opus_model": "test-opus",
    "sonnet_model": "test-sonnet",
    "haiku_model": "test-haiku"
  }
}"#;
        fs::write(&providers_path, providers_content).unwrap();

        // Create claude settings
        let claude_dir = temp_dir.join(".claude");
        let _ = fs::create_dir_all(&claude_dir);
        let settings_path = claude_dir.join("settings.json");
        let settings_content = r#"{
  "env": {
    "ANTHROPIC_AUTH_TOKEN": "old-token",
    "ANTHROPIC_BASE_URL": "https://old-url.com",
    "ANTHROPIC_MODEL": "old-model",
    "ANTHROPIC_DEFAULT_OPUS_MODEL": "old-opus",
    "ANTHROPIC_DEFAULT_SONNET_MODEL": "old-sonnet",
    "ANTHROPIC_DEFAULT_HAIKU_MODEL": "old-haiku"
  }
}"#;
        fs::write(&settings_path, settings_content).unwrap();

        // Read providers
        let content = fs::read_to_string(&providers_path).unwrap();
        let providers: HashMap<String, ModelProvider> = serde_json::from_str(&content).unwrap();
        let provider = providers.get("test_provider").unwrap();

        // Update settings
        let mut settings: serde_json::Value =
            serde_json::from_str(&fs::read_to_string(&settings_path).unwrap()).unwrap();
        let env = settings.get_mut("env").unwrap().as_object_mut().unwrap();

        env.insert(
            "ANTHROPIC_AUTH_TOKEN".to_string(),
            serde_json::Value::String(provider.api_key.clone()),
        );
        env.insert(
            "ANTHROPIC_BASE_URL".to_string(),
            serde_json::Value::String(provider.base_url.clone()),
        );
        env.insert(
            "ANTHROPIC_MODEL".to_string(),
            serde_json::Value::String(provider.opus_model.clone()),
        );
        env.insert(
            "ANTHROPIC_DEFAULT_OPUS_MODEL".to_string(),
            serde_json::Value::String(provider.opus_model.clone()),
        );
        env.insert(
            "ANTHROPIC_DEFAULT_SONNET_MODEL".to_string(),
            serde_json::Value::String(provider.sonnet_model.clone()),
        );
        env.insert(
            "ANTHROPIC_DEFAULT_HAIKU_MODEL".to_string(),
            serde_json::Value::String(provider.haiku_model.clone()),
        );

        fs::write(
            &settings_path,
            serde_json::to_string_pretty(&settings).unwrap(),
        )
        .unwrap();

        // Verify
        let updated: serde_json::Value =
            serde_json::from_str(&fs::read_to_string(&settings_path).unwrap()).unwrap();
        let env = updated.get("env").unwrap();
        assert_eq!(env["ANTHROPIC_AUTH_TOKEN"], "my-api-key");
        assert_eq!(env["ANTHROPIC_BASE_URL"], "https://api.test.com/anthropic");
        assert_eq!(env["ANTHROPIC_MODEL"], "test-opus");
        assert_eq!(env["ANTHROPIC_DEFAULT_OPUS_MODEL"], "test-opus");
        assert_eq!(env["ANTHROPIC_DEFAULT_SONNET_MODEL"], "test-sonnet");
        assert_eq!(env["ANTHROPIC_DEFAULT_HAIKU_MODEL"], "test-haiku");

        // Cleanup
        let _ = fs::remove_dir_all(&temp_dir);
    }
}
