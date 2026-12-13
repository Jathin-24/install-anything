import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import './index.css'
import App from './App.tsx'
import AdminConsole from './Admin.tsx'
import ToolPage from './ToolPage.tsx'
import { Help, Quickstart, Requested } from './Pages.tsx'

const path = window.location.pathname.replace(/\/+$/, '')
const tool = /^\/tools\/([a-z0-9][a-z0-9._-]{0,39})$/.exec(path)

function route() {
  if (path === '/admin') return <AdminConsole />
  if (path === '/quickstart') return <Quickstart />
  if (path === '/requested') return <Requested />
  if (path === '/help') return <Help />
  if (tool) return <ToolPage name={tool[1]} />
  return <App />
}

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    {route()}
  </StrictMode>,
)
