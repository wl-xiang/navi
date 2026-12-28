import React from 'react'
import ReactDOM from 'react-dom/client'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { App } from './App'
import { UIProvider } from './features/theme/UIProvider'
import { installLegacyFocusVisible } from './lib/focus'
import { installFlexGapPolyfill } from './lib/flex-gap'
import { installRangeProgressFallback } from './lib/range-progress'
import './styles/index.css'
import './styles/workspace.css'

installLegacyFocusVisible()
installFlexGapPolyfill()
installRangeProgressFallback()

const queryClient = new QueryClient({ defaultOptions: { queries: { retry: 1, refetchOnWindowFocus: false }, mutations: { retry: 0 } } })
ReactDOM.createRoot(document.getElementById('root')!).render(<React.StrictMode><QueryClientProvider client={queryClient}><UIProvider><App /></UIProvider></QueryClientProvider></React.StrictMode>)
