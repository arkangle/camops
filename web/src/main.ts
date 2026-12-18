import { createApp } from 'vue'
import { VueQueryPlugin } from '@tanstack/vue-query'
import { configure } from '@arkangle/govue-web'
import App from './App.vue'
import router from './router'
import './assets/main.css'

// No authentication: the API is open. Paths carry their own /api/v1 prefix.
configure({ authDisabled: true, apiBase: '' })

createApp(App)
  .use(router)
  .use(VueQueryPlugin, {
    queryClientConfig: {
      defaultOptions: {
        queries: { retry: false, refetchOnWindowFocus: false },
      },
    },
  })
  .mount('#app')
