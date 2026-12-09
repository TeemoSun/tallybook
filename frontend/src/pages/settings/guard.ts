// 设置表单离开守卫：返回链接、一级导航与浏览器后退共享同一份未保存守卫。
import { useCallback, useEffect, useRef } from 'react'
import type { Nav } from '../../App'
import type { ConfirmFn } from '../../ui'

export function useLeaveGuard(
  nav: Nav,
  opts: { dirty: boolean; reset: () => void },
  confirm: ConfirmFn,
) {
  const stateRef = useRef(opts)
  stateRef.current = opts
  const guard = useCallback(() => {
    if (!stateRef.current.dirty) return true
    void confirm({
      title: '放弃未保存的修改？',
      message: '离开后修改不会保存。',
      confirmLabel: '放弃修改',
      cancelLabel: '继续编辑',
      danger: true,
    }).then((ok) => {
      if (ok) {
        stateRef.current.reset()
        nav.confirmPending()
      }
    })
    return false
  }, [confirm, nav])
  useEffect(() => {
    nav.registerGuard(guard)
    return () => nav.registerGuard(null)
  }, [nav, guard])
}
