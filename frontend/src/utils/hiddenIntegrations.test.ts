import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'

import { HIDDEN_CONNECTORS, HIDDEN_IM_PLATFORMS, visibleConnector, visiblePlatform } from './hiddenIntegrations.ts'

const imPanel = readFileSync(new URL('../components/IMChannelPanel.vue', import.meta.url), 'utf8')
const dsDialog = readFileSync(new URL('../views/knowledge/settings/DataSourceEditorDialog.vue', import.meta.url), 'utf8')

test('China-only IM platforms are not offered, the overseas ones are', () => {
  const shown = ['wecom', 'feishu', 'lark', 'slack', 'telegram', 'dingtalk', 'mattermost', 'wechat', 'qqbot', 'yunzhijia']
    .filter(value => visiblePlatform({ value }))
  assert.deepEqual(shown, ['lark', 'slack', 'telegram', 'mattermost'])
})

test('China-only data sources are not offered, the overseas ones are', () => {
  const shown = ['feishu', 'lark', 'feishu_drive', 'lark_drive', 'notion', 'confluence', 'yuque', 'dingtalk', 'ima', 'rss', 'gitlab']
    .filter(type => visibleConnector({ type }))
  assert.deepEqual(shown, ['lark', 'lark_drive', 'notion', 'confluence', 'rss', 'gitlab'])
})

test('every hidden name is one the pickers list, so a rename upstream cannot unhide it silently', () => {
  for (const value of HIDDEN_IM_PLATFORMS) assert.match(imPanel, new RegExp(`value: '${value}'`))
  for (const type of HIDDEN_CONNECTORS) assert.match(dsDialog, new RegExp(`type: '${type}'`))
})

test('both pickers still apply the filter after a merge', () => {
  assert.match(imPanel, /v-for="item in platformOptions\.filter\(visiblePlatform\)"/)
  assert.match(dsDialog, /v-for="def in connectorDefs\.filter\(visibleConnector\)"/)
})
