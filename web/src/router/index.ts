import { createRouter, createWebHistory } from 'vue-router'

export default createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', redirect: '/cameras' },
    { path: '/cameras', name: 'cameras', component: () => import('@/views/CamerasView.vue') },
    { path: '/cameras/new', name: 'camera-new', component: () => import('@/views/CameraFormView.vue') },
    {
      path: '/cameras/:slug/edit',
      name: 'camera-edit',
      component: () => import('@/views/CameraFormView.vue'),
      props: true,
    },
    {
      path: '/cameras/:slug',
      name: 'camera',
      component: () => import('@/views/CameraControlView.vue'),
      props: true,
    },
    { path: '/broadcasts', name: 'broadcasts', component: () => import('@/views/BroadcastsView.vue') },
    { path: '/broadcasts/new', name: 'broadcast-new', component: () => import('@/views/BroadcastFormView.vue') },
    {
      path: '/broadcasts/:id(\\d+)/edit',
      name: 'broadcast-edit',
      component: () => import('@/views/BroadcastFormView.vue'),
      props: (r) => ({ id: Number(r.params.id) }),
    },
    {
      path: '/broadcasts/:id(\\d+)',
      name: 'broadcast',
      component: () => import('@/views/BroadcastView.vue'),
      props: (r) => ({ id: Number(r.params.id) }),
    },
    { path: '/atem', name: 'switchers', component: () => import('@/views/AtemSwitchersView.vue') },
    { path: '/atem/new', name: 'switcher-new', component: () => import('@/views/AtemSwitcherView.vue') },
    {
      path: '/atem/:id(\\d+)',
      name: 'switcher',
      component: () => import('@/views/AtemSwitcherView.vue'),
      props: (r) => ({ id: Number(r.params.id) }),
    },
    { path: '/settings', name: 'settings', component: () => import('@/views/SettingsView.vue') },
    { path: '/help', name: 'help', component: () => import('@/views/HelpView.vue') },
    { path: '/:pathMatch(.*)*', redirect: '/cameras' },
  ],
})
