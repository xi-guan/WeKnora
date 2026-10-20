// China-only integrations this fork does not offer; only the pickers hide them, so saved channels and sources still open
export const HIDDEN_IM_PLATFORMS = new Set(['wecom', 'feishu', 'dingtalk', 'wechat', 'qqbot', 'yunzhijia'])
export const HIDDEN_CONNECTORS = new Set(['feishu', 'feishu_drive', 'yuque', 'dingtalk', 'ima'])

export const visiblePlatform = (option: { value: string }) => !HIDDEN_IM_PLATFORMS.has(option.value)
export const visibleConnector = (def: { type: string }) => !HIDDEN_CONNECTORS.has(def.type)
