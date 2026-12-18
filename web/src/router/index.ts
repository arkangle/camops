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
    { path: '/:pathMatch(.*)*', redirect: '/cameras' },
  ],
})
