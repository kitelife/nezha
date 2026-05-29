# claude code 使用信息统计展示

功能名称：CC 使用统计

~/.claude/stats-cache.json 中记录了 claude code 各种使用统计信息。其中：

- 基于 dailyActivity 的数据，提供天粒度和月粒度的统计趋势图
  - messageCount：消息数
  - sessionCount: 会话数
  - toolCallCount：工具调用数
- 基于 dailyModelTokens 的数据，
  - 提供时间维度（天粒度和月粒度）的 token 使用量的统计趋势图
  - 提供模型维度分天粒度和月粒度的 token 使用量的统计趋势图
