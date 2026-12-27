<p align="center">
  <strong>English</strong> &nbsp;·&nbsp; <a href="README.ru.md">Русский</a> &nbsp;·&nbsp; <a href="https://trigun0x2.github.io/GoOrb-poe1/">GoOrb website</a>
</p>

<p align="center">
  <img src="docs/goorb.svg" width="100%" alt="GoOrb · Path of Exile · Ctrl + D">
</p>

<h1 align="center">GoOrb — Path of Exile 1 Price Checker</h1>

<p align="center">
  GoOrb is a free, open-source <strong>Path of Exile 1 trade overlay for Windows</strong>.<br>
  Hover over a drop and press <kbd>Ctrl</kbd> + <kbd>D</kbd> to compare listings, filter item rolls or check currency exchange rates.
</p>

<p align="center">
  <a href="https://github.com/trigun0x2/GoOrb-poe1/releases/latest/download/GoOrb.exe"><img src="docs/download-en.svg" width="268" alt="Download GoOrb.exe for Windows"></a><br>
  <sub>Windows 10 / 11 x64 &nbsp; · &nbsp; No installation required &nbsp; · &nbsp; EN / RU</sub>
</p>

<p align="center">
  <a href="https://github.com/trigun0x2/GoOrb-poe1/releases/latest">Release notes</a> &nbsp; · &nbsp; <a href="https://github.com/trigun0x2/GoOrb-poe1/releases/latest/download/GoOrb-windows-amd64.zip">ZIP</a> &nbsp; · &nbsp; <a href="https://github.com/trigun0x2/GoOrb-poe1/releases/latest">SHA-256</a> &nbsp; · &nbsp; <a href="#virustotal">VirusTotal</a> &nbsp; · &nbsp; <a href="PRIVACY.md">Privacy</a> &nbsp; · &nbsp; <a href="https://t.me/GoOrbushka">Telegram</a>
</p>

<p align="center">
  <a href="https://github.com/trigun0x2/GoOrb-poe1/releases"><img alt="Downloads Count" src="docs/downloads.svg"></a>
</p>

> This is a Path of Exile 1 fork of [GoOrb by ward-sentry](https://github.com/ward-sentry/GoOrb), which supports Path of Exile 2. Both can run side by side: this version keeps its settings in `%APPDATA%\GoOrb-PoE1`.

## Your first price check

1. **Pick your league.** Run **GoOrb.exe** and left-click the tray icon. In **Settings**, choose **Trade league**. You can do this before launching the game. For a private league, open the same list and click **+ Add private league…**, then enter its exact name from the trade site, such as `My League (PL12345)`. If listings don't load, see [private league sign-in](#private-league-sign-in).
2. **Check an item.** Set PoE to **Windowed Fullscreen**. Hover over the item, press **Ctrl+D** and release both keys. Select the properties you care about.
3. **Compare listings.** Hover over the price table for **0.4 seconds** to search. Click a row to compare the seller’s item with yours. Click it again to close the comparison.

| Shortcut | What it does |
| --- | --- |
| <kbd>Ctrl</kbd> + <kbd>D</kbd> | Check an item or currency. Pin the results to keep them while checking another item. |
| <kbd>Alt</kbd> | Hold to read the game tooltip. Release to return to the same filters and results. |
| <kbd>Shift</kbd> + <kbd>Space</kbd> | Open saved stash searches with chat closed. |
| <kbd>Esc</kbd> | Dismiss the price panel. Pinned lists and Settings stay open. |

## Make GoOrb yours

<details>
<summary><strong>Filters, sliders and pinned prices</strong></summary>

Implicit modifiers start unchecked. Select them manually when they matter.

In **Settings**, open **Default search mode**. Choose **Online**, **Instant buyout** or **Online + instant buyout**. GoOrb remembers your choice. Click **⇄** above the listings to switch modes for the current item only. **Both** includes online sellers and instant buyouts.

| Goal | Action |
| --- | --- |
| Change shortcuts | In **Settings**, open **Price check** (Ctrl+D) or **Regex** (Shift+Space), or set a key for **Paste bound regex**. Press the new shortcut and select **Save**. |
| Check a Normal item | GoOrb selects **Normal** and uses the item's level as a minimum. |
| Check Viscera | GoOrb searches the same body part and selects its modifiers. Drawbacks accept the same or a smaller penalty. |
| Price a fractured base | Turn on **Craft** below the filters. GoOrb searches the same base with your fractured modifier and ignores the ordinary ones. |
| Search by number of links | Set **Links** on any item with sockets, for example **6** to price a six-linked copy. On items that can't have six links, it is under the extra filters. |
| Narrow the search | Select **Same base** or **iLvl**. Click **Corrupted** to cycle through the options. |
| Filter by rarity | Pick **Normal**, **Magic**, **Rare** or **Unique** below **iLvl**. **Non-unique** excludes uniques. **Any** clears the rarity filter. |
| Find the item you checked | The gold ring marks where you pressed **Ctrl+D** until you close or pin the panel. |
| Change a roll’s range | Drag the slider or click **Min** or **Max** to type or use the mouse wheel. The gold mark shows your roll. Right-click a field to clear it. |
| Highlight sellers | Open **Me, friends & enemies** in **Settings**. Enter full account names from **Seller**, including any `#1234` tag, one per line. **You** appears in gold, **Friend** in blue and **Enemy** in red, including in pinned lists. |
| Apply a number | Hover over the listings to search with the current value. You can skip Enter. Press Esc while editing to undo. |
| Choose roll limits | **Min** starts each check at the item’s value or higher. **Max** accepts the same value or lower. **Exact** matches it exactly. |
| Apply suggested bounds | Use **±10%**. The tolerance depends on the item. Switching modes preserves your checkboxes. |
| Keep prices on screen | Click the pin next to **×**. Drag the title bar to move the window or any edge or corner to resize it. **Ctrl+D** opens a separate check. |
| Refresh listings | Click **↻** to search again with the same league, mode and filters. Click the pin again to edit the filters. |
| See more listings | Click **Collapse** to hide the filters. Scroll down for more results. |
| Open the trade site | Click **Trade ↗** to open the same search in your browser. |

</details>

<details>
<summary><strong>Saved stash searches and regex</strong></summary>

Open your stash or a vendor with chat closed. Press **Shift+Space** and click **+ Add regex**. Enter the search exactly as you would in PoE, including any quotes. A title is optional. The list shows the title when provided, otherwise the search itself.

Click a row to enter it in the game's search box. Use the pencil to edit or delete a search. GoOrb saves your list locally across restarts.

To use one search without opening the list, click ⚡ next to it, then set a key in **Settings → Paste bound regex**. Pressing that key replaces the text in the game's search box. Only one search can be bound at a time; click ⚡ again to unbind it. Have the stash or vendor open first, because GoOrb can't see whether a search box is available. The key does nothing while you type in chat.

The list opens beside the left inventory panel. Click the pin to keep it open while applying searches or checking items with **Ctrl+D**. Drag the title bar to move it.

</details>

<details>
<summary><strong>Chat commands and custom shortcuts</strong></summary>

| Key | Command | In game |
| --- | --- | --- |
| <kbd>F3</kbd> | `/clear` | Clear the chat window. |
| <kbd>F5</kbd> | `/hideout` | Travel to your hideout when the area allows it. |
| <kbd>F6</kbd> | `/remaining` | Check how many monsters remain in the area. |
| <kbd>F7</kbd> | `/deaths` | See your character’s death count. |
| <kbd>F8</kbd> | `/played` | See time played on this character. |

**Close chat first.** If you opened chat with the mouse, the shortcut could send an unfinished message. Holding a key won’t repeat the command.

In **Settings**, choose **Chat commands**. Pick a command and assign **F1–F12** or **Off**. GoOrb saves your changes automatically.

For a custom shortcut, choose **+ Add command**, type one slash command, click the shortcut field and press your keys. Click **Save**. Select the entry in the same menu to edit or delete it. If you already use F3 for another command, GoOrb keeps that assignment.

</details>

<details>
<summary><strong>Rate limits, caching and Ping Trade</strong></summary>

Request limits appear in a compact bar at the bottom of the price panel. Hover for counts and time windows. Enable **Show rate limit** in **Settings** to show the details alongside the panel every time you press **Ctrl+D**. Both parts move and close together.

**Rate Limit Guard** is on by default under **Settings → Requests**. When one search remains, GoOrb keeps it in reserve and pauses new searches for **at least 30 seconds**. The countdown also applies to **Refresh** and pinned windows. You can still compare loaded items. Once the timer ends, hover over the list again or click **Refresh**.

Turning the guard off lets requests continue even when the local counter reaches 100%. This increases the risk of HTTP 429. GoOrb still tracks usage, spaces out searches and respects server cooldowns.

GoOrb reuses matching searches and listing details for up to **five minutes**. Use **Refresh** for current prices. Server cooldowns survive a restart and turn the affected rows red even when the last reported percentages were low.

If you see frequent rate limit warnings, try increasing **Extra time to prevent spurious rate limiting** in **Settings**. The default **2 s** extends a 10-second window to 12 seconds.

Green means under 70% used, yellow 70–89%, and red 90% or more. A red countdown shows a pause. A dash means no current data.

Open **Ping Trade** from **Settings** for one test search for a Ruby Ring in your selected league. It counts against your search limit. The console shows timings for this request only. Press **0** or **Esc** to close it.

</details>

## VirusTotal

**Why might an antivirus flag GoOrb?** GoOrb uses `SetWindowsHookExW` to detect shortcuts while PoE is in focus. When you press **Ctrl+D**, it uses `SendInput` to send **Ctrl+C** to the game and copy the item description. Malware can use these Windows features too, so antivirus engines may treat them as suspicious.

**Check your file.** Open PowerShell in the folder containing GoOrb.exe and run

```powershell
Get-FileHash .\GoOrb.exe -Algorithm SHA256
```

Compare the result with the `GoOrb.exe` entry in `SHA256SUMS.txt` for your version. A match confirms the file is identical to the published download. If the hashes differ, don’t run it.

## Common questions

<details>
<summary><strong>How do I update GoOrb?</strong></summary>

GoOrb checks GitHub for stable releases at startup and every six hours. Click the notification or right-click the tray icon and choose **Check Update**. If an update is available, GoOrb asks whether to install it.

Choose **Yes** to download the new EXE, verify its SHA-256 and restart GoOrb automatically. Your league, language and shortcuts are saved. You can keep playing.

</details>

<details>
<summary><strong>How are prices calculated?</strong></summary>

The minimum and median use loaded listings in the first listing’s currency. The number beside **Median** tells you how many prices were included.

For currency, **Ctrl+D** shows hourly averages from completed trades. Click a price to enter a current in-game rate and press **Enter**. Manual rates last 30 minutes. Comparisons exclude gold fees.

Pin a currency to see one rate for **Sell** and one for **Buy**. The **≈** symbol marks an estimate or a rounded price. Unpin to see the full rates.

</details>

<details>
<summary><strong>What if the panel won’t open or no listings appear?</strong></summary>

If nothing opens, press **Ctrl+D** in the game and open **Settings**. The latest status appears beside the client language at the bottom. **Hotkeys registered** means GoOrb recognized the game. **Shortcut received** confirms the key combination reached GoOrb.

If **PoE is running as administrator** appears, restart the game without administrator privileges. If you need to keep the game elevated, exit GoOrb from the tray and run **GoOrb.exe** as administrator. Click the warning in **Settings** to see these steps again.

If the table is empty, check your league, uncheck some properties, or click **Trade ↗** to search in your browser.

</details>

<details>
<summary><strong>What does GoOrb read and send?</strong></summary>

When you press **Ctrl+D**, the game replaces your clipboard contents with the item description. GoOrb reads it once and switches to English or Russian to match the item text. It uses GGG for leagues and hourly exchange rates, and poe.ninja for supported price estimates.

GoOrb starts with an empty cookie jar. It keeps cookies issued directly to it by the official trade site in memory until they expire or you exit. Only listing searches and listing details on that site use them. GoOrb never reads browser cookies.

#### Private league sign-in

The trade site can reject private league searches from visitors who aren't signed in. You can optionally give GoOrb your trade site session:

1. Sign in at [pathofexile.com](https://www.pathofexile.com/) in your browser and press **F12**.
2. Open **Application** (Chrome, Edge) or **Storage** (Firefox), then **Cookies → https://www.pathofexile.com**. Copy the value of `POESESSID`.
3. In GoOrb, open **Settings → Trade league → Edit private leagues…**, paste it and click **Save**.

**This cookie gives access to your Path of Exile account. Never share it or post it in an issue.** GoOrb encrypts it for your Windows account in `session.dat` and sends it only to the official trade search, only for the private leagues you added. Signed-in searches are linked to your account. Click **Forget cookie** to delete it. Signing out in the browser should also end that session.

Hovering over the table, pinning an empty list or clicking **↻** can send your league and search filters to the trade site. Listing search uses the trade site’s own API, which is outside GGG’s [public API](https://www.pathofexile.com/developer/docs#gettingstarted). GGG has not confirmed permission for this use. See the [terms of use](https://www.pathofexile.com/legal/terms-of-use-and-privacy-policy).

With the default trade source enabled, GoOrb also refreshes the list of available filters every six hours. This request contains no item data. An **unconfirmed** modifier stays grey until its filter is available. Changes apply on your next **Ctrl+D**.

To disable listing requests, exit GoOrb from the tray, set `"listingsURL": ""` in `%APPDATA%\GoOrb-PoE1\config.json`, then restart GoOrb. **Trade ↗** still works.

</details>

---

[MIT License](LICENSE) · [Build and release process](docs/development.md#release-process)

[Developer guide](docs/development.md) · [Report a problem](https://github.com/trigun0x2/GoOrb-poe1/issues) · [Montserrat](internal/desktop/assets/montserrat/OFL.txt) · Currency icons © Grinding Gear Games

This product isn't affiliated with or endorsed by Grinding Gear Games in any way.
