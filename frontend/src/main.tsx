import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import './tokens.css'
import './styles.css'
import App from './App'

// ?theme=dark|light 手动覆盖（测试与将来设置页扩展用），默认跟随系统。
const theme = new URLSearchParams(window.location.search).get('theme')
if (theme === 'dark' || theme === 'light') {
  document.documentElement.dataset.theme = theme
}

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
)
