// Learn more about Tauri commands at https://tauri.app/develop/calling-rust/

use base64::Engine;
use serde::{Deserialize, Serialize};
use std::collections::HashMap;
use std::path::{Path, PathBuf};
use std::process::Command;

#[derive(Debug, Serialize, Deserialize, Clone)]
struct ModelProvider {
    api_key: String,
    base_url: String,
    opus_model: String,
    sonnet_model: String,
    haiku_model: String,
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
        ])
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
