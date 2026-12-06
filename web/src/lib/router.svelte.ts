// A small hash router: #/storage, #/shares/new …
export const route = $state({ path: location.hash.slice(1) || '/' })

window.addEventListener('hashchange', () => { route.path = location.hash.slice(1) || '/' })

export function go(path: string) { location.hash = path }
