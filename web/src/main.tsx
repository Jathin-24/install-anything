import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import './index.css'
import App from './App.tsx'
import AdminConsole from './Admin.tsx'

const path = window.location.pathname.replace(/\/+$/, '')

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    {path === '/admin' ? <AdminConsole /> : <App />}
  </StrictMode>,
)
