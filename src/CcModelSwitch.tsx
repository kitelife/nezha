import { useState, useEffect } from "react";
import { invoke } from "@tauri-apps/api/core";
import { Button, message, Card, Space, Tag, Spin } from "antd";
import { SwapOutlined } from "@ant-design/icons";

interface ModelProvider {
  api_key: string;
  base_url: string;
  opus_model: string;
  sonnet_model: string;
  haiku_model: string;
}

function CcModelSwitch() {
  const [providers, setProviders] = useState<Record<string, ModelProvider>>({});
  const [currentProvider, setCurrentProvider] = useState<string>("");
  const [loading, setLoading] = useState(false);
  const [messageApi, contextHolder] = message.useMessage();

  useEffect(() => {
    loadProviders();
  }, []);

  const loadProviders = async () => {
    setLoading(true);
    try {
      const result = await invoke<Record<string, ModelProvider>>("read_cc_model_providers");
      setProviders(result);
      const current = await invoke<string | null>("get_current_cc_model_provider");
      if (current) {
        setCurrentProvider(current);
      }
    } catch (e) {
      messageApi.open({ type: "error", content: `加载配置失败: ${e}` });
    } finally {
      setLoading(false);
    }
  };

  const onSwitch = async (providerId: string) => {
    setLoading(true);
    try {
      const result = await invoke<string>("switch_cc_model_provider", { providerId });
      setCurrentProvider(providerId);
      messageApi.open({ type: "success", content: result });
    } catch (e) {
      messageApi.open({ type: "error", content: `切换失败: ${e}` });
    } finally {
      setLoading(false);
    }
  };

  const providerIds = Object.keys(providers);
  providerIds.sort((a, b) => {
    if (a === currentProvider) return -1;
    if (b === currentProvider) return 1;
    return a.localeCompare(b);
  });

  return (
    <>
      {contextHolder}
      <div style={{ width: "100%" }}>
        <Spin spinning={loading}>
          {providerIds.length === 0 ? (
            <Card>
              <p style={{ textAlign: "center", color: "#999" }}>
                未找到模型提供商配置，请在 ~/.x-nezha/cc_model_providers.json 中添加配置
              </p>
            </Card>
          ) : (
            <Space direction="vertical" style={{ width: "100%" }} size="middle">
              {providerIds.map((id) => {
                const provider = providers[id];
                const isActive = currentProvider === id;
                return (
                  <Card
                    key={id}
                    size="small"
                    extra={
                      <Button
                        type={isActive ? "primary" : "default"}
                        icon={<SwapOutlined />}
                        loading={loading}
                        onClick={() => onSwitch(id)}
                      >
                        切换
                      </Button>
                    }
                    title={
                      <Space>
                        <span>{id}</span>
                        {isActive && <Tag color="green">当前</Tag>}
                      </Space>
                    }
                  >
                    <div style={{ fontSize: 13, color: "#666" }}>
                      <div>Base URL: {provider.base_url}</div>
                      <div>Opus: {provider.opus_model} | Sonnet: {provider.sonnet_model} | Haiku: {provider.haiku_model}</div>
                    </div>
                  </Card>
                );
              })}
            </Space>
          )}
        </Spin>
      </div>
    </>
  );
}

export default CcModelSwitch;
