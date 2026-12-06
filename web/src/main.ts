import { mount } from 'svelte'
import './app.css'
import App from './App.svelte'

const saved = localStorage.getItem('hz-theme')
const dark = saved ? saved === 'dark' : matchMedia('(prefers-color-scheme: dark)').matches
document.documentElement.dataset.theme = dark ? 'dark' : 'light'

export default mount(App, { target: document.getElementById('app')! })
