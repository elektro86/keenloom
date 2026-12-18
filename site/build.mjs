import { readFileSync, writeFileSync, mkdirSync, rmSync, copyFileSync } from 'node:fs'
import MarkdownIt from 'markdown-it'
import anchor from 'markdown-it-anchor'

const base = '/keenloom/'
const origin = 'https://nikpsov.github.io'
const repo = 'https://github.com/nikpsov/keenloom'
const out = '../dist/keenloom'
const read = path => readFileSync(path, 'utf8')
const write = (path, data) => writeFileSync(out + '/' + path, data)
const guides = [
  ['quickstart', 'Настройка VK TURN', 'Создайте сервер MRTT или qWDTT, подключите клиент и настройте маршрутизацию устройств.'],
  ['hub', 'Хаб и узлы', 'Объедините сети нескольких роутеров и управляйте удалёнными узлами из одной панели.'],
  ['troubleshooting', 'Диагностика', 'Проверьте подключение, устраните ошибки DNS и соберите логи для обращения в поддержку.']
]
const md = new MarkdownIt().use(anchor, {
  slugify: title => title.toLowerCase().replace(/[^\p{L}\p{N} -]/gu, '').replaceAll(' ', '-')
})
const esc = md.utils.escapeHtml
const readme = read('../README.md')
const donation = readme.match(/\((https:\/\/yoomoney\.ru\/to\/\d+)\)/)?.[1]
if (!donation) throw Error('Проверьте ссылку ЮMoney в README')
const installation = readme.split(/^## Установка\r?$/m)[1]?.split(/^## /m)[0]
if (!installation?.includes('install.sh')) throw Error('Проверьте раздел установки README')

rmSync(out, { recursive: true, force: true })
mkdirSync(out, { recursive: true })
copyFileSync('../frontend/static/favicon.svg', out + '/logo.svg')
copyFileSync('../docs/assets/banner.jpg', out + '/banner.jpg')
copyFileSync('network.svg', out + '/network.svg')
copyFileSync('ui.js', out + '/ui.js')
write('style.css', read('../frontend/src/styles/tokens.css').split('@theme inline')[0] + read('style.css'))

const pages = new Map()
function page(path, title, description, body) {
  const url = origin + base + path
  const links = guides.map(([id, name]) =>
    `<a href="${base}${id}/" ${path === id+'/' ? 'aria-current="page"' : ''}>${name}</a>`).join('')
  const brand = `<a class="brand" href="${base}"><img width="34" height="34" src="${base}logo.svg" alt="">Keenloom</a>`
  pages.set(path, `<!doctype html>
<html lang="ru"><head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="light dark">
<title>${title}</title>
<meta name="description" content="${description}">
<link rel="canonical" href="${url}">
<meta property="og:url" content="${url}">
<meta property="og:title" content="${title}">
<meta property="og:description" content="${description}">
<meta property="og:type" content="${path ? 'article' : 'website'}">
<meta property="og:image" content="${origin + base}banner.jpg">
<meta name="twitter:card" content="summary_large_image">
<link rel="icon" href="${base}logo.svg">
<link rel="stylesheet" href="${base}style.css">
<script src="${base}ui.js" defer></script></head>
<body><header><div class="wrap bar">${brand}<nav>${links}</nav>
<a href="${repo}">GitHub ↗</a>
<button id="theme" aria-label="Сменить тему">◐</button></div></header>
<main class="wrap">${body}</main>
<footer class="wrap">${brand}<a href="${repo}/releases">Релизы ↗</a>
<a href="${repo}/issues">Обратная связь ↗</a><a href="${repo}/blob/main/LICENSE">GPLv3</a>
<a class="donate" href="${donation}" target="_blank" rel="noopener noreferrer">
<svg width="18" height="18" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M12 21 3 12C-3 5 6-1 12 6 18-1 27 5 21 12Z"/></svg>
Поддержать через ЮMoney ↗</a></footer>
</body></html>`)
}

const cards = guides.map(([id, name, summary], i) =>
  `<a class="card" href="${base}${id}/"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="${[
    'M3 4h18v6H3z M3 14h18v6H3z M6 7h1 M6 17h1',
    'M9 2h6v6H9z M2 16h6v6H2z M16 16h6v6h-6z M12 8v4 M5 16v-4h14v4',
    'M1 12h6l3-9 4 18 3-9h6'
  ][i] ?? 'M4 3h16v18H4z M8 8h8 M8 13h8'}"/></svg><h3>${name} <span>→</span></h3>${summary}</a>`).join('')
page('', 'Keenloom — VK TURN для Keenetic и Netcraze',
  'Установка Keenloom через Entware на KeeneticOS 5.x. Настройка сервера и клиента VK TURN, туннелей MRTT и qWDTT и объединение сетей роутеров.',
  `<section class="hero"><div><strong>KeeneticOS 5.x · Entware</strong>
  <h1>VK TURN для<br><em>Keenetic</em> и <em>Netcraze</em></h1>
  <p>Настройте сервер или клиент MRTT и qWDTT на роутере. Выбирайте устройства для туннеля и объединяйте сети в веб-панели Keenloom.</p>
  <div class="actions"><a href="#установка">Установить Keenloom ↓</a><a href="#guides">Документация</a></div></div>
  <img src="${base}network.svg" width="480" height="360" alt=""></section>
  <section id="guides"><h2>Руководства</h2><div class="cards">${cards}</div></section>
  <section id="установка"><h2>Установка на роутер</h2>${md.render(installation)}
  <details><summary>Файлы OPKG</summary><a href="${base}install.sh">install.sh</a>
  ${['aarch64-3.10','mipsel-3.4','mips-3.4'].map(a => `<a href="${base}${a}/Packages">${a}</a>`).join(' ')}</details></section>`)

for (const [id, name, summary] of guides) {
  const tokens = md.parse(read('../docs/guide/' + id + '.md'), {})
  const toc = []
  for (const [i, token] of tokens.entries()) {
    if (token.type === 'heading_open' && token.tag === 'h2') {
      toc.push(`<a href="#${token.attrGet('id')}">${esc(tokens[i+1].content)}</a>`)
    }
    for (const link of token.children ?? []) {
      if (link.type !== 'link_open') continue
      const href = decodeURI(link.attrGet('href'))
      link.attrSet('href', href.replace('../../README.md#установка', base+'#установка')
        .replace(/^([\w-]+)\.md(?=#|$)/, base+'$1/'))
    }
  }
  const html = md.renderer.render(tokens, md.options, {})
  page(id+'/', name + ' — Keenloom', summary,
    `<div class="guide"><aside><b>На этой странице</b>${toc.join('')}</aside>
    <article>${html}<a href="${repo}/edit/main/docs/guide/${id}.md">Предложить правку ↗</a></article></div>`)
}
for (const [path, html] of pages) {
  for (const [, href] of html.matchAll(/href="([^"]*)"/g)) {
    const url = new URL(href, origin + base + path)
    if (url.origin !== origin || !url.pathname.endsWith('/')) continue
    const target = pages.get(url.pathname.slice(base.length))
    if (!target || (url.hash && !target.includes('id="' + decodeURIComponent(url.hash.slice(1)) + '"')))
      throw Error(path + ' → ' + href)
  }
  mkdirSync(out+'/'+path, { recursive: true })
  write(path+'index.html', html)
}
write('sitemap.xml', `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
${[...pages.keys()].map(p => '<url><loc>'+origin+base+p+'</loc></url>').join('\n')}
</urlset>`)
