<p align="center">
  <strong>English</strong> &nbsp;·&nbsp; <a href="README.ru.md">Русский</a>
</p>

<h1 align="center">
  <img src="internal/desktop/assets/goorb.png" width="76" alt=""><br>
  GoOrb
</h1>

<p align="center">
  Check item prices and compare currency rates in <strong>Path of Exile 2</strong>.<br>
  Press <kbd>Ctrl</kbd> + <kbd>D</kbd> to open the price panel beside your inventory.
</p>

<p align="center">
  <a href="https://github.com/ward-sentry/GoOrb/releases/latest/download/GoOrb.exe"><img src="docs/download-en.svg" width="268" alt="Download GoOrb.exe for Windows"></a><br>
  Windows 10 / 11 x64 &nbsp;·&nbsp; No installation required<br>
  <a href="https://github.com/ward-sentry/GoOrb/releases/latest">Release notes, ZIP &amp; VirusTotal lookup</a> &nbsp;·&nbsp; <a href="https://t.me/GoOrbushka">Telegram · @GoOrbushka</a>
</p>

<p align="center">
  <a href="https://github.com/ward-sentry/GoOrb/releases"><img alt="Downloads Count" src="docs/downloads.svg"></a>
</p>

## Your first price check

1. Run **GoOrb.exe**. Right-click the GoOrb icon in the Windows system tray and choose your league under **Trade league**.
2. Set PoE 2 to **Windowed Fullscreen**. Hover over an item, press **Ctrl+D** and release both keys. The panel stays open as you move the cursor. Press **Esc**, click **×** or click outside the panel to close it. Pinned windows stay open.
3. Select the mods that matter to you. Hover over the price table for **0.4 seconds** to load matching listings. Click a listing to see the seller’s item beside yours. Click it again to close the comparison.

Hold **Alt** in the game to hide the price panel and read the item tooltip. Release **Alt** to return to the same filters, listings and scroll position. Pinned windows stay visible.

<table>
  <tr>
    <th width="50%">Item prices</th>
    <th width="50%">Currency exchange</th>
  </tr>
  <tr>
    <td valign="top">
      <a href="docs/overlay.png"><img src="docs/overlay.png" width="100%" alt="Ruby Ring with life and resistance sliders and matching listings"></a>
    </td>
    <td valign="top">
      <a href="docs/exchange-en.png"><img src="docs/exchange-en.png" width="100%" alt="Divine Orb rates with the best sale in Exalted Orbs and the cheapest purchase in Chaos Orbs"></a>
      <p><strong>Which currency should I pay with?</strong></p>
      <p>GoOrb highlights the best rate in green. Here, 100 Chaos is worth 310 Exalted. Paying in Chaos instead of spending 314 Exalted saves you <strong>4 Exalted</strong> per Divine.</p>
    </td>
  </tr>
</table>

<p align="center"><em>Sample prices and sellers. Click either screenshot to enlarge it.</em></p>

## Adjust your search

Implicit modifiers such as belt charm slots start unchecked. Select them manually when they matter.

Request limits appear in a compact bar at the bottom of the price panel. Hover for counts and time windows. Enable **Show rate limit** in the tray to show the details alongside the panel every time you press **Ctrl+D**. Both parts move and close together.

When one search remains, GoOrb keeps it in reserve and pauses new searches for **at least 30 seconds**. The countdown also applies to **Refresh** and pinned windows. A red timer means a limit is full or the server has requested a pause. You can still compare loaded items. Once the timer ends, hover over the list again or click **Refresh**.

GoOrb reuses matching searches and listing details for up to **five minutes**. Use **Refresh** for current prices. Server cooldowns survive a restart and turn the affected rows red even when the last reported percentages were low.

If you see frequent rate limit warnings, try increasing **Extra time to prevent spurious rate limiting** in the tray. The default **2 s** extends a 10-second window to 12 seconds.

Green means under 70% used, yellow 70–89%, and red 90% or more. A red countdown shows a pause. A dash means no current data.

Open **Ping Trade** from the tray for one test search for a Ruby Ring in your selected league. It counts against your search limit. The console shows timings for this request only. Press **0** or **Esc** to close it.

Right-click the tray icon and open **Default search mode**. Choose **Online**, **Instant buyout** or **Online + instant buyout**. GoOrb remembers your choice. Click **⇄** above the listings to switch modes for the current item only. **Both** includes online sellers and instant buyouts.

| Goal | Action |
| --- | --- |
| Change shortcuts | In the tray, open **Bind → Price check** (Ctrl+D) or **Bind → Regex** (Shift+Space). Press the new shortcut and select **Save**. |
| Check a Normal item | GoOrb selects **Normal** and uses the item's level and socket count as minimums when available. |
| Narrow the search | Select **Same base** or **iLvl**. Click **Corrupted** to cycle through the options. |
| Filter by rarity | Pick **Normal**, **Magic**, **Rare** or **Unique** below **iLvl**. **Non-unique** excludes uniques. **Any** clears the rarity filter. |
| Find the item you checked | The gold ring marks where you pressed **Ctrl+D** until you close or pin the panel. |
| Change a roll’s range | Drag the slider or click **Min** or **Max** to type or use the mouse wheel. The gold mark shows your roll. Right-click a field to clear it. |
| Highlight sellers | Open **Me, friends & enemies** in the tray. Enter full account names from **Seller**, including any `#1234` tag, one per line. **You** appears in gold, **Friend** in blue and **Enemy** in red, including in pinned lists. |
| See each seller’s roll | Right-click a numeric property’s checkbox. A yellow outline marks the one property shown in the listings. Right-click it again to clear it. GoOrb remembers the choice per unique or base type. |
| Apply a number | Hover over the listings to search with the current value. You can skip Enter. Press Esc while editing to undo. |
| Choose roll limits | **Min** starts each check at the item’s value or higher. **Max** accepts the same value or lower. **Exact** matches it exactly. |
| Apply suggested bounds | Use **±10%**. The tolerance depends on the item. Switching modes preserves your checkboxes. |
| Keep prices on screen | Click the pin next to **×**. Drag the title bar to move the window or any edge or corner to resize it. **Ctrl+D** opens a separate check. |
| Refresh listings | Click **↻** to search again with the same league, mode and filters. Click the pin again to edit the filters. |
| See more listings | Click **Collapse** to hide the filters. Scroll down for more results. |
| Open the trade site | Click **Trade ↗** to open the same search in your browser. |

## Saved stash searches

Open your stash or a vendor with chat closed. Press **Shift+Space** and click **+ Add regex**. Enter the search exactly as you would in PoE 2, including any quotes. A title is optional. The list shows the title when provided, otherwise the search itself.

Click a row to enter it in the game's search box. Use the pencil to edit or delete a search. GoOrb saves your list locally across restarts.

The list opens beside the left inventory panel. Click the pin to keep it open while applying searches or checking items with **Ctrl+D**. Drag the title bar to move it.

## Chat shortcuts

| Key | Command | In game |
| --- | --- | --- |
| <kbd>F3</kbd> | `/clear` | Clear the chat window. |
| <kbd>F5</kbd> | `/hideout` | Travel to your hideout when the area allows it. |
| <kbd>F6</kbd> | `/remaining` | Check how many monsters remain in the area. |
| <kbd>F7</kbd> | `/deaths` | See your character’s death count. |
| <kbd>F8</kbd> | `/played` | See time played on this character. |

**Close chat first.** If you opened chat with the mouse, the shortcut could send an unfinished message. Holding a key won’t repeat the command.

Right-click GoOrb in the system tray and choose **Chat commands**. Pick a command and assign **F1–F12** or **Off**. GoOrb saves your changes automatically.

For a custom shortcut, choose **+ Add command**, type one slash command, click the shortcut field and press your keys. Click **Save**. Select the entry in the same menu to edit or delete it. If you already use F3 for another command, GoOrb keeps that assignment.

## Common questions

<details>
<summary><strong>How do I update GoOrb?</strong></summary>

GoOrb checks GitHub for stable releases at startup and every six hours. Click the notification or right-click the tray icon and choose **Check for updates**. If an update is already available, choose **Update to…**.

Choose **Yes** to download the new EXE, verify its SHA-256 and restart GoOrb automatically. Your league, language and shortcuts are saved. You can keep playing.

</details>

<details>
<summary><strong>How are prices calculated?</strong></summary>

The minimum and median use loaded listings in the first listing’s currency. The number beside **Median** tells you how many prices were included.

For currency, **Ctrl+D** shows hourly averages from completed trades. Click a price to enter a current in-game rate and press **Enter**. Manual rates last 30 minutes. Comparisons exclude gold fees.

Pin a currency to see one sell rate (**WTS**) and one buy rate (**WTB**). The **≈** symbol marks an estimate or a rounded price. Unpin to see the full rates.

</details>

<details>
<summary><strong>What if the panel won’t open or no listings appear?</strong></summary>

If nothing opens, press **Ctrl+D** in the game and check the GoOrb tray menu. The last status appears below the client language. **Hotkeys registered** means GoOrb recognized the game. **Shortcut received** confirms the key combination reached GoOrb.

If **PoE 2 is running as administrator** appears, restart the game without administrator privileges. If you need to keep the game elevated, exit GoOrb from the tray and run **GoOrb.exe** as administrator. Click the warning in the tray menu to see these steps again.

If the table is empty, check your league, uncheck some properties, or click **Trade ↗** to search in your browser.

</details>

<details>
<summary><strong>What does GoOrb read and send?</strong></summary>

When you press **Ctrl+D**, the game replaces your clipboard contents with the item description. GoOrb reads it once and switches to English or Russian to match the item text. It uses PoE2Scout for leagues and supported price estimates, and GGG for hourly exchange rates.

GoOrb starts with an empty cookie jar. It keeps cookies issued directly to it by the official trade site in memory until they expire or you exit. Only listing searches and listing details on that site use them. GoOrb never reads browser cookies.

Hovering over the table, pinning an empty list or clicking **↻** can send your league and search filters to the trade site. Listing search uses `trade2`, which is outside GGG’s [public API](https://www.pathofexile.com/developer/docs#gettingstarted). GGG has not confirmed permission for this use. See the [terms of use](https://www.pathofexile.com/legal/terms-of-use-and-privacy-policy).

With the default trade source enabled, GoOrb also refreshes the list of available filters every six hours. This request contains no item data. An **unconfirmed** modifier stays grey until its filter is available. Changes apply on your next **Ctrl+D**.

To disable listing requests, exit GoOrb from the tray, set `"listingsURL": ""` in `%APPDATA%\GoOrb\config.json`, then restart GoOrb. **Trade ↗** still works.

</details>

---

[Developer guide](docs/development.md) · [Report a problem](https://github.com/ward-sentry/GoOrb/issues) · [Montserrat](internal/desktop/assets/montserrat/OFL.txt) · Currency icons © Grinding Gear Games

This product isn't affiliated with or endorsed by Grinding Gear Games in any way.
