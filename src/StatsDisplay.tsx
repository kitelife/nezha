import { useEffect, useState } from "react";
import { invoke } from "@tauri-apps/api/core";
import { Card, Col, Row, Spin, Statistic, Typography, Empty } from "antd";
import {
  BarChartOutlined,
  ThunderboltOutlined,
  MessageOutlined,
  ToolOutlined,
} from "@ant-design/icons";
import {
  LineChart,
  Line,
  BarChart,
  Bar,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  Legend,
  ResponsiveContainer,
  AreaChart,
  Area,
} from "recharts";

const { Title, Text } = Typography;

interface DailyActivity {
  date: string;
  message_count: number;
  session_count: number;
  tool_call_count: number;
}

interface DailyModelTokens {
  date: string;
  tokens_by_model: Record<string, number>;
}

interface StatsCache {
  version?: number;
  last_computed_date?: string;
  daily_activity: DailyActivity[];
  daily_model_tokens: DailyModelTokens[];
}

interface MonthlyData {
  month: string;
  message_count: number;
  session_count: number;
  tool_call_count: number;
}

interface MonthlyTokenData {
  month: string;
  [model: string]: number | string;
}

const ACTIVITY_COLORS = {
  message_count: "#5b8ff9",
  session_count: "#61ddaa",
  tool_call_count: "#f6bd16",
};

const ACTIVITY_LABELS: Record<string, string> = {
  message_count: "消息数",
  session_count: "会话数",
  tool_call_count: "工具调用数",
};

const MODEL_COLORS = [
  "#5b8ff9",
  "#61ddaa",
  "#f6bd16",
  "#e86452",
  "#9270ca",
  "#6dc8ec",
  "#5d7092",
  "#35c5c1",
  "#d0c48c",
  "#e09bb3",
];

function aggregateMonthly(data: DailyActivity[]): MonthlyData[] {
  const grouped: Record<string, MonthlyData> = {};
  for (const d of data) {
    const month = d.date.substring(0, 7);
    if (!grouped[month]) {
      grouped[month] = { month, message_count: 0, session_count: 0, tool_call_count: 0 };
    }
    grouped[month].message_count += d.message_count;
    grouped[month].session_count += d.session_count;
    grouped[month].tool_call_count += d.tool_call_count;
  }
  return Object.values(grouped).sort((a, b) => a.month.localeCompare(b.month));
}

function aggregateTokensMonthly(
  data: DailyModelTokens[]
): { monthly: MonthlyTokenData[]; monthlyTotal: { month: string; total: number }[]; models: string[] } {
  const grouped: Record<string, Record<string, number>> = {};
  const modelSet = new Set<string>();
  for (const d of data) {
    const month = d.date.substring(0, 7);
    if (!grouped[month]) grouped[month] = {};
    for (const [model, tokens] of Object.entries(d.tokens_by_model)) {
      modelSet.add(model);
      grouped[month][model] = (grouped[month][model] || 0) + tokens;
    }
  }
  const models = Array.from(modelSet).sort();
  const monthly: MonthlyTokenData[] = Object.entries(grouped)
    .map(([month, byModel]) => {
      const row: MonthlyTokenData = { month };
      let total = 0;
      for (const m of models) {
        const v = byModel[m] || 0;
        row[m] = v;
        total += v;
      }
      row["合计"] = total;
      return row;
    })
    .sort((a, b) => (a.month as string).localeCompare(b.month as string));
  const monthlyTotal = monthly.map((row) => {
    let total = 0;
    for (const m of models) total += (row[m] as number) || 0;
    return { month: row.month as string, total };
  });
  return { monthly, monthlyTotal, models };
}

function prepareDailyTokens(
  data: DailyModelTokens[]
): { daily: Record<string, number | string>[]; dailyTotal: Record<string, number | string>[]; models: string[] } {
  const modelSet = new Set<string>();
  const daily: Record<string, number | string>[] = [];
  const dailyTotal: Record<string, number | string>[] = [];
  for (const d of data) {
    const row: Record<string, number | string> = { date: d.date };
    let total = 0;
    for (const [model, tokens] of Object.entries(d.tokens_by_model)) {
      modelSet.add(model);
      row[model] = tokens;
      total += tokens;
    }
    daily.push(row);
    dailyTotal.push({ date: d.date, total });
  }
  daily.sort((a, b) => (a.date as string).localeCompare(b.date as string));
  dailyTotal.sort((a, b) => (a.date as string).localeCompare(b.date as string));
  return { daily, dailyTotal, models: Array.from(modelSet) };
}

export default function StatsDisplay() {
  const [stats, setStats] = useState<StatsCache | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    invoke<StatsCache>("read_stats_cache")
      .then(setStats)
      .catch((e) => setError(String(e)))
      .finally(() => setLoading(false));
  }, []);

  if (loading) {
    return (
      <div style={{ textAlign: "center", padding: 80 }}>
        <Spin size="large" />
      </div>
    );
  }

  if (error) {
    return (
      <Empty description={`读取统计数据失败: ${error}`} />
    );
  }

  if (!stats || (stats.daily_activity.length === 0 && stats.daily_model_tokens.length === 0)) {
    return (
      <Empty description="暂无统计数据。请先使用 Claude Code 产生一些使用记录。" />
    );
  }

  const monthlyActivity = aggregateMonthly(stats.daily_activity);
  const { monthly: monthlyTokens, monthlyTotal, models: tokenModels } = aggregateTokensMonthly(
    stats.daily_model_tokens
  );
  const { daily: dailyTokens, dailyTotal } = prepareDailyTokens(stats.daily_model_tokens);

  const totalMessages = stats.daily_activity.reduce((s, d) => s + d.message_count, 0);
  const totalSessions = stats.daily_activity.reduce((s, d) => s + d.session_count, 0);
  const totalToolCalls = stats.daily_activity.reduce((s, d) => s + d.tool_call_count, 0);

  return (
    <div style={{ padding: "0 0 16px 0" }}>
      {stats.last_computed_date && (
        <Text type="secondary" style={{ display: "block", marginBottom: 16 }}>
          数据更新至: {stats.last_computed_date}
        </Text>
      )}

      <Row gutter={16} style={{ marginBottom: 24 }}>
        <Col span={8}>
          <Card>
            <Statistic
              title="总消息数"
              value={totalMessages}
              prefix={<MessageOutlined />}
              valueStyle={{ color: ACTIVITY_COLORS.message_count }}
            />
          </Card>
        </Col>
        <Col span={8}>
          <Card>
            <Statistic
              title="总会话数"
              value={totalSessions}
              prefix={<BarChartOutlined />}
              valueStyle={{ color: ACTIVITY_COLORS.session_count }}
            />
          </Card>
        </Col>
        <Col span={8}>
          <Card>
            <Statistic
              title="总工具调用"
              value={totalToolCalls}
              prefix={<ToolOutlined />}
              valueStyle={{ color: ACTIVITY_COLORS.tool_call_count }}
            />
          </Card>
        </Col>
      </Row>

      <Title level={4}>
        <BarChartOutlined /> 活动趋势
      </Title>

      <Row gutter={[16, 16]} style={{ marginBottom: 24 }}>
        <Col span={12}>
          <Card title="每日活动趋势" size="small">
            <ResponsiveContainer width="100%" height={280}>
              <LineChart data={stats.daily_activity}>
                <CartesianGrid strokeDasharray="3 3" />
                <XAxis
                  dataKey="date"
                  tick={{ fontSize: 11 }}
                  angle={-45}
                  textAnchor="end"
                  height={60}
                />
                <YAxis tick={{ fontSize: 11 }} />
                <Tooltip />
                <Legend />
                {Object.entries(ACTIVITY_LABELS).map(([key, label]) => (
                  <Line
                    key={key}
                    type="monotone"
                    dataKey={key}
                    name={label}
                    stroke={ACTIVITY_COLORS[key as keyof typeof ACTIVITY_COLORS]}
                    strokeWidth={2}
                    dot={false}
                  />
                ))}
              </LineChart>
            </ResponsiveContainer>
          </Card>
        </Col>
        <Col span={12}>
          <Card title="每月活动趋势" size="small">
            <ResponsiveContainer width="100%" height={280}>
              <BarChart data={monthlyActivity}>
                <CartesianGrid strokeDasharray="3 3" />
                <XAxis dataKey="month" tick={{ fontSize: 11 }} />
                <YAxis tick={{ fontSize: 11 }} />
                <Tooltip />
                <Legend />
                {Object.entries(ACTIVITY_LABELS).map(([key, label]) => (
                  <Bar
                    key={key}
                    dataKey={key}
                    name={label}
                    fill={ACTIVITY_COLORS[key as keyof typeof ACTIVITY_COLORS]}
                  />
                ))}
              </BarChart>
            </ResponsiveContainer>
          </Card>
        </Col>
      </Row>

      <Title level={4}>
        <ThunderboltOutlined /> Token 使用趋势
      </Title>

      {stats.daily_model_tokens.length > 0 ? (
        <>
          <Row gutter={[16, 16]} style={{ marginBottom: 24 }}>
            <Col span={12}>
              <Card title="每日 Token 用量" size="small">
                <ResponsiveContainer width="100%" height={280}>
                  <AreaChart data={dailyTotal}>
                    <CartesianGrid strokeDasharray="3 3" />
                    <XAxis
                      dataKey="date"
                      tick={{ fontSize: 11 }}
                      angle={-45}
                      textAnchor="end"
                      height={60}
                    />
                    <YAxis tick={{ fontSize: 11 }} />
                    <Tooltip />
                    <Area
                      type="monotone"
                      dataKey="total"
                      name="Token 总量"
                      stroke="#5b8ff9"
                      fill="#5b8ff9"
                      fillOpacity={0.3}
                    />
                  </AreaChart>
                </ResponsiveContainer>
              </Card>
            </Col>
            <Col span={12}>
              <Card title="每月 Token 用量" size="small">
                <ResponsiveContainer width="100%" height={280}>
                  <BarChart data={monthlyTotal} layout="vertical">
                    <CartesianGrid strokeDasharray="3 3" />
                    <XAxis type="number" tick={{ fontSize: 11 }} />
                    <YAxis type="category" dataKey="month" tick={{ fontSize: 11 }} width={60} />
                    <Tooltip />
                    <Bar dataKey="total" name="Token 总量" fill="#5b8ff9" />
                  </BarChart>
                </ResponsiveContainer>
              </Card>
            </Col>
          </Row>
          <Row gutter={[16, 16]} style={{ marginBottom: 24 }}>
            <Col span={12}>
              <Card title="每日 Token 用量（按模型）" size="small">
                <ResponsiveContainer width="100%" height={280}>
                  <BarChart data={dailyTokens}>
                    <CartesianGrid strokeDasharray="3 3" />
                    <XAxis
                      dataKey="date"
                      tick={{ fontSize: 11 }}
                      angle={-45}
                      textAnchor="end"
                      height={60}
                    />
                    <YAxis tick={{ fontSize: 11 }} />
                    <Tooltip />
                    <Legend />
                    {tokenModels.map((model, i) => (
                      <Bar
                        key={model}
                        dataKey={model}
                        name={model}
                        stackId="a"
                        fill={MODEL_COLORS[i % MODEL_COLORS.length]}
                      />
                    ))}
                  </BarChart>
                </ResponsiveContainer>
              </Card>
            </Col>
            <Col span={12}>
              <Card title="每月 Token 用量（按模型）" size="small">
                <ResponsiveContainer width="100%" height={280}>
                  <BarChart data={monthlyTokens} layout="vertical">
                    <CartesianGrid strokeDasharray="3 3" />
                    <XAxis type="number" tick={{ fontSize: 11 }} />
                    <YAxis type="category" dataKey="month" tick={{ fontSize: 11 }} width={60} />
                    <Tooltip />
                    <Legend />
                    {tokenModels.map((model, i) => (
                      <Bar
                        key={model}
                        dataKey={model}
                        name={model}
                        stackId="a"
                        fill={MODEL_COLORS[i % MODEL_COLORS.length]}
                      />
                    ))}
                  </BarChart>
                </ResponsiveContainer>
              </Card>
            </Col>
          </Row>
        </>
      ) : (
        <Empty description="暂无 Token 使用数据" />
      )}
    </div>
  );
}
