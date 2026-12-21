// Run node site/build.mjs to build the standalone Pages directory.
import { readFileSync, writeFileSync, mkdirSync, copyFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
process.chdir(fileURLToPath(new URL('../', import.meta.url)))
const out = 'dist/site/'
const root = 'https://ward-sentry.github.io/GoOrb/'
const repo = 'https://github.com/ward-sentry/GoOrb'
const latest = repo + '/releases/latest'
const version = readFileSync('internal/version/version.go','utf8').match(/Number\s+= "([\d.]+)"/)[1]
const count = readFileSync('docs/downloads.svg','utf8').match(/>(\d+)<\/tspan>/)[1]
const save = (path, text) => writeFileSync(out + path, text)
mkdirSync(out, { recursive:true })
for (const file of ['site/style.css','site/main.js','internal/desktop/assets/goorb.png',
  'docs/overlay.png','docs/exchange-en.png','docs/settings-en.png']) {
  copyFileSync(file, out + file.split('/').pop())
}
save('sitemap.xml', `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
  <url><loc>${root}</loc></url>
  <url><loc>${root}ru.html</loc></url>
</urlset>`)
save('robots.txt', 'User-agent: *\nAllow: /\nSitemap: '+root+'sitemap.xml\n')
for (const lang of ['en','ru']) {
  const t = (en,ru) => lang === 'en' ? en : ru
  const url = root + t('','ru.html')
  const title = t('GoOrb — Path of Exile 2 Price Checker for Windows','GoOrb — проверка цен в Path of Exile 2 для Windows')
  const desc = t('Free, open-source PoE 2 trade overlay for Windows. Compare item prices, filter rolls and check currency exchange rates in Path of Exile 2 with Ctrl+D.',
    'Бесплатный прайсчекер для PoE 2 на Windows. Нажмите Ctrl+D в Path of Exile 2, чтобы сравнить цены на предметы, выбрать свойства или проверить курс валюты.')
  const guide = repo + '/blob/master/' + t('README.md','README.ru.md')
  const panels = [
    ['overlay.png', t('Price check','Оценка'), t('Find the roll that matters.','Сравните нужное свойство.'),
     t('Right-click a property checkbox to see its value for every listing. Here, 14 Ex buys a ring with +85 Life. For 20 Ex, you can get +96.',
       'Нажмите правой кнопкой на флажок свойства, чтобы увидеть его значение у каждого продавца. В примере за 14 Ex можно купить кольцо с +85 здоровья, а за 20 Ex — с +96.')],
    ['exchange-en.png', t('Currency','Валюта'), t('Pay in Chaos or Exalted?','Хаосы или экзальты?'),
     t('GoOrb highlights the better rate in green. Estimates use trades from the last full hour. Enter current rates to compare offers before gold fees.',
       'Выгодный курс подсвечен зелёным. Оценка основана на сделках за последний завершённый час. Введите текущие курсы для сравнения без комиссии в золоте.')],
    ['settings-en.png', t('Settings','Настройки'), t('Set your trade defaults.','Настройте поиск под себя.'),
     t('Choose your league, shortcuts and default search mode. If you prefer instant buyouts, choose them once and GoOrb remembers.',
       'Выберите лигу, горячие клавиши и режим поиска. Если покупаете только через мгновенный выкуп, включите его один раз. GoOrb запомнит выбор.')]
  ]
  const steps = [
    [t('Run GoOrb.exe','Запустите GoOrb.exe'),t('Click the tray icon and choose your trade league in Settings.','Нажмите на значок в трее и выберите лигу торговли в настройках.')],
    [t('Press Ctrl+D','Нажмите Ctrl+D'),t('Use Windowed Fullscreen in PoE 2. Hover over an item, press the shortcut and choose your filters.','Включите оконный режим без рамки в PoE 2. Наведите мышь на предмет, нажмите сочетание и выберите фильтры.')],
    [t('Compare offers','Сравните лоты'),t('Hover over the price table for 0.4 seconds to search. Click a row to inspect the seller’s item.','Задержите курсор над таблицей цен на 0,4 секунды для поиска. Нажмите на строку, чтобы увидеть предмет продавца.')]
  ]
  const schema = { '@context':'https://schema.org','@type':'SoftwareApplication',name:'GoOrb',url,description:desc,
    operatingSystem:'Windows 10, Windows 11',applicationCategory:'UtilitiesApplication',inLanguage:['en','ru'],
    offers:{'@type':'Offer',price:0,priceCurrency:'USD'},downloadUrl:latest+'/download/GoOrb.exe',image:root+'goorb.png'}
  save(t('index.html','ru.html'), `<!doctype html>
<html lang="${lang}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>${title}</title>
<meta name="description" content="${desc}">
<link rel="canonical" href="${url}">
<link rel="alternate" hreflang="en" href="${root}">
<link rel="alternate" hreflang="ru" href="${root}ru.html">
<link rel="alternate" hreflang="x-default" href="${root}">
<meta property="og:type" content="website">
<meta property="og:title" content="${title}">
<meta property="og:description" content="${desc}">
<meta property="og:url" content="${url}">
<meta property="og:image" content="${root}goorb.png">
<meta name="twitter:card" content="summary">
<link rel="icon" href="goorb.png">
<link rel="stylesheet" href="style.css">
<script type="application/ld+json">${JSON.stringify(schema)}</script>
<script defer src="main.js"></script>
</head>
<body>
<header><nav>
<a class="brand" href="#top"><img src="goorb.png" width="36" height="36" alt="">GoOrb</a>
<a class="nav" href="#preview">${t('Features','Возможности')}</a>
<a class="nav" href="#start">${t('Quick start','Как начать')}</a>
<a class="nav" href="${root}diamond/">${t('Diamond calculator','Калькулятор Diamond')} ↗</a>
<a class="lang" href="${t('ru.html','index.html')}" lang="${t('ru','en')}">${t('Русский','English')}</a>
<a class="github" href="${repo}">GitHub ↗</a>
</nav></header>
<main id="top">
<section class="hero">
<div class="copy">
<div class="label">Path of Exile 2 · ${t('Price checker','Прайсчекер')}</div>
<h1>${t('Know your<br><em>loot’s worth.</em>','Сколько стоит<br><em>ваш дроп?</em>')}</h1>
<p>${t('Press <kbd>Ctrl</kbd> + <kbd>D</kbd> to compare item prices and currency rates right beside your inventory.','Нажмите <kbd>Ctrl</kbd> + <kbd>D</kbd>, чтобы сравнить цены на предметы и курсы валют прямо у инвентаря.')}</p>
<a class="download" href="${latest}/download/GoOrb.exe"><svg width="18" height="18" viewBox="0 0 18 18" fill="currentColor" aria-hidden="true"><path d="M0 0h8v8H0zm10 0h8v8h-8zM0 10h8v8H0zm10 0h8v8h-8z"/></svg>${t('Download for Windows','Скачать для Windows')}</a>
<a class="zip" href="${latest}/download/GoOrb-windows-amd64.zip">ZIP ↓</a>
<small>Windows 10 / 11 x64 &nbsp;·&nbsp; ${t('Free · No installation','Бесплатно · Без установки')}</small>
</div>
<div class="art" aria-hidden="true">
<svg viewBox="-250 -250 500 500" fill="none" stroke="currentColor">
<defs><filter id="warm" color-interpolation-filters="sRGB"><feColorMatrix values="1 0 0 0 0  0 1 0 0 0  0 0 1 0 0  1 0 -1 1 0"/></filter></defs>
<circle r="239" opacity=".35"/><circle r="219"/><circle r="212" stroke-width="4" stroke-dasharray="1 5.66"/>
<circle r="185" opacity=".5"/><path d="M0-239 239 0 0 239 -239 0Z" opacity=".5"/>
${Array.from({length:8},(_,i)=>`<g transform="rotate(${i*45})"><path d="M0-247 7-219 0-191 -7-219Z" fill="#211614"/><path d="M0-230 3-219 0-208 -3-219Z" fill="#efc68b"/></g>`).join('')}
</svg>
<img src="goorb.png" alt="" fetchpriority="high">
</div>
</section>
<div class="stats"><a href="${latest}" id="version">v${version}</a><a href="${repo}/releases"><b id="downloads">${count}</b> ${t('downloads','скачиваний')}</a><a href="${repo}/blob/master/LICENSE">${t('Open source','Открытый код')} · MIT</a><a href="${latest}/download/SHA256SUMS.txt">SHA-256 ↗</a></div>
<section id="preview">
<div class="label">GoOrb &nbsp; / &nbsp; ${t('Inside the overlay','Внутри оверлея')}</div>
<h2>${t('A closer look.','Как это выглядит.')}</h2>
<div class="switch" hidden>${panels.map(([,name],i)=>`<button aria-controls="panel${i}" aria-pressed="${i===0}">${name}</button>`).join('')}</div>
${panels.map(([img,name,heading,body],i)=>`<article id="panel${i}"><div><h3>${heading}</h3><p>${body}</p><a href="${img}">${t('View full screenshot','Открыть скриншот')} ↗</a></div><a class="shot" href="${img}"><img loading="lazy" src="${img}" alt="GoOrb · ${name}"></a></article>`).join('')}
<small>${t('English interface. Sample prices and listings.','Интерфейс на английском. Цены и лоты приведены для примера.')}</small>
</section>
<section id="start"><div class="label">${t('Quick start','Первый запуск')}</div>
<h2>${t('Your first price check.','Первая проверка цены.')}</h2>
<ol>${steps.map(([heading,body])=>`<li><strong>${heading}</strong><p>${body}</p></li>`).join('')}</ol>
<p class="notice">${t('GoOrb is an independent, open-source Windows overlay. Listing searches use trade2, outside GGG’s public API. GGG has not confirmed permission for this use.','GoOrb — независимый оверлей для Windows с открытым кодом. Поиск лотов использует trade2 вне публичного API GGG. GGG не подтвердила разрешение на такое использование.')} <a href="${guide}">${t('User guide','Руководство')} ↗</a></p>
</section>
</main>
<footer><a href="${repo}">GoOrb</a><a href="${repo}/blob/master/PRIVACY.md${t('','#русский')}">${t('Privacy','Конфиденциальность')}</a><a href="https://t.me/GoOrbushka">Telegram ↗</a><a href="${repo}/issues">${t('Report a bug','Сообщить об ошибке')} ↗</a>
<a href="${root}diamond/">Heart of the Well · ${t('Diamond calculator','Прогноз роллов')}</a>
<small>${t('GoOrb is not affiliated with or endorsed by Grinding Gear Games.','GoOrb не связан с Grinding Gear Games и не получил одобрения компании.')} · ${t('Currency icons','Иконки валют')} © Grinding Gear Games</small></footer>
</body></html>`)
}
