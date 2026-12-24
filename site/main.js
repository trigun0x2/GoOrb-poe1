const picker = document.querySelector('.switch')
const buttons = [...picker.querySelectorAll('button')]
function show(selected) {
  for (const button of buttons) {
    button.setAttribute('aria-pressed', button === selected)
    document.getElementById(button.getAttribute('aria-controls')).hidden = button !== selected
  }
}
buttons.forEach(button => button.addEventListener('click', () => show(button)))
show(buttons[0])
picker.hidden = false

// Use the repository's six-hour total rather than paging through every release.
async function update(url, id, pattern) {
  try {
    const response = await fetch(url, { credentials: 'omit' })
    if (!response.ok) return
    const match = (await response.text()).match(pattern)
    if (match) document.getElementById(id).textContent = match[1]
  } catch {
    // The local snapshot stays visible offline.
  }
}
update('https://raw.githubusercontent.com/trigun0x2/GoOrb-poe1/master/docs/downloads.svg', 'downloads', />(\d+)<\/tspan>/)
update('https://api.github.com/repos/trigun0x2/GoOrb-poe1/releases/latest', 'version', /"tag_name"\s*:\s*"(v\d+\.\d+\.\d+)"/)
