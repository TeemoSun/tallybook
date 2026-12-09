// 设置模块路由：目录 + 五个子页。手机子页显示返回链接与当前标题；桌面复用目录列。
import type { Nav } from '../../App'
import { CategoriesSettingsPage } from './CategoriesSettingsPage'
import { ModelSettingsPage } from './ModelSettingsPage'
import { RetentionSettingsPage } from './RetentionSettingsPage'
import { SettingsIndex } from './SettingsIndex'
import { StatusSettingsPage } from './StatusSettingsPage'
import { WechatSettingsPage } from './WechatSettingsPage'

export type SettingsSub = 'wechat' | 'model' | 'categories' | 'retention' | 'status'

export function SettingsPage({ sub, nav }: { sub: SettingsSub | null; nav: Nav }) {
  if (sub === 'wechat') return <WechatSettingsPage nav={nav} />
  if (sub === 'model') return <ModelSettingsPage nav={nav} />
  if (sub === 'categories') return <CategoriesSettingsPage nav={nav} />
  if (sub === 'retention') return <RetentionSettingsPage nav={nav} />
  if (sub === 'status') return <StatusSettingsPage nav={nav} />
  return <SettingsIndex nav={nav} />
}
