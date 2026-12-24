import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { installBridge, isWebTarget } from './bridge'
import './styles.css'

const root = createRoot(document.getElementById('root')!)

async function mountApp() {
  // 组件在模块顶层读取 window.markgo，需先装好桥接再加载界面
  await installBridge()
  const { App } = await import('./App')
  root.render(
    <StrictMode>
      <App />
    </StrictMode>
  )
}

async function bootstrap() {
  if (isWebTarget) {
    const { checkWebAuth } = await import('./bridge/web')
    const status = await checkWebAuth()
    if (status.authEnabled && !status.authenticated) {
      const { LoginScreen } = await import('./components/LoginScreen')
      root.render(
        <StrictMode>
          <LoginScreen onSuccess={() => void mountApp()} />
        </StrictMode>
      )
      return
    }
  }
  await mountApp()
}

void bootstrap()
