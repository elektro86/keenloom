const scheme = document.querySelector('meta[name="color-scheme"]')
try { scheme.content = localStorage.getItem('theme') || scheme.content } catch {}
document.querySelector('#theme').onclick = () => {
  const dark = scheme.content === 'dark' ||
    (scheme.content !== 'light' && matchMedia('(prefers-color-scheme: dark)').matches)
  scheme.content = dark ? 'light' : 'dark'
  try { localStorage.setItem('theme', scheme.content) } catch {}
}
for (const pre of document.querySelectorAll('pre')) {
  const button = document.createElement('button')
  button.textContent = 'Копировать'
  button.onclick = async () => {
    try {
      await navigator.clipboard.writeText(pre.querySelector('code').textContent.trim())
      button.textContent = 'Скопировано'
    } catch {
      getSelection().selectAllChildren(pre.querySelector('code'))
      button.textContent = 'Скопируйте вручную'
    }
    setTimeout(() => button.textContent = 'Копировать', 2200)
  }
  pre.prepend(button)
}
