import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import './index.css'
import App from './App.tsx'
import AdminConsole from './Admin.tsx'
import ToolPage from './ToolPage.tsx'

const path = window.location.pathname.replace(/\/+$/, '')
const tool = /^\/tools\/([a-z0-9][a-z0-9._-]{0,39})$/.exec(path)

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    {path === '/admin' ? <AdminConsole /> : tool ? <ToolPage name={tool[1]} /> : <App />}
  </StrictMode>,
)
