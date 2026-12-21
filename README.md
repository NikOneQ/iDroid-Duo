<p align="center">
  <img src="assets/idroid-logo.svg" alt="iDroid Duo" width="96" height="96">
</p>

<h1 align="center">iDroid Duo</h1>

<p align="center">
  The iPhone Duo's iOS on a Samsung Galaxy Z Fold8 — both screens, the hinge, at 120 Hz.<br>
  A fork of <a href="https://github.com/tiann/iDroid">tiann/iDroid</a>.
</p>

<p align="center">
  <a href="#english">English</a> · <a href="#русский">Русский</a> ·
  <a href="ROADMAP-DUO.md">Roadmap</a> · <a href="https://github.com/tiann/iDroid">Upstream iDroid</a>
</p>

---

## English

### What it is

[iDroid](https://github.com/tiann/iDroid) runs an unmodified iOS on Android inside an ordinary
app: natively on the phone's arm64 CPU, without root, flashing, CPU emulation or a hypervisor.
A small program, `ikernel`, stands in for Apple's XNU kernel, and iOS's Metal is drawn through
the phone's Vulkan GPU.

Upstream iDroid boots an iPhone 14's firmware. **iDroid Duo** boots the firmware of Apple's
foldable **iPhone Duo** (`iPhone19,4`, iOS 27.2.1, build 24B91034) instead, and fits it to a
foldable Android phone, so that iOS behaves on the Fold the way it does on the Duo:

| Fold8 | iOS sees |
| --- | --- |
| Cover screen | the Duo's outer panel (1398 × 2034, 460 ppi) |
| Inner screen | the Duo's inner panel (1878 × 2670, 430 ppi), with the Duo's two-page Home Screen |
| Folding / unfolding | the Duo's hinge sensor; iOS moves from one panel to the other |
| 120 Hz display | iOS draws at 120 frames a second (ProMotion) |

### The phone it is made for

**Samsung Galaxy Z Fold8** (SM-F971B), Snapdragon 8 Elite Gen 5 (SM8850) with an
**Adreno 840**, One UI 9 / Android 17. Other phones that upstream iDroid supports may boot it
too, but the panels, the hinge and the tuning are the Fold8's; nothing else is tested.

### What this fork changes

On top of upstream iDroid (currently merged up to **v0.11** and main of 2026-12-21, d10d0d8):

- **The Duo's firmware**: the app downloads the iPhone Duo IPSW from Apple and prepares it
  (`tools/fwprep`), with the Duo's device tree and IOKit registry.
- **Two panels and a hinge**: both of the Duo's displays are described to iOS, each with its own
  digitizer; the app follows the Fold's hinge and tells iOS which panel is on.
- **The inner panel**: QuartzCore is patched to honour the panel's rotation (it lies on its side),
  so the picture and touches are upright; the panel is reported as sRGB, as the Fold shows it.
- **The A20's instructions**: the Duo's chip has CSSC instructions the Fold's CPU lacks; they are
  run as native code.
- **Smoothness**: the Adreno's clock is held up from the first touch of a gesture (an idle GPU
  takes ~250 ms to clock up), SwiftUI draws with the GPU, an idle socket no longer spins a CPU.
- **Gestures**: the Home swipe that One UI keeps for itself is passed on to iOS.
- **Wallpaper**: `tools/wallpaper` makes a still wallpaper for iOS from a picture.

### Status

Work in progress, used daily as a second system is the goal. It boots to the Home Screen on
both screens; Home, widgets, Settings, Control Center and Notification Center work. Smoothness is
the first priority: on the cover screen Home paging runs at about 100 frames a second
(85 % of frames on time at 120 Hz), the inner screen somewhat lower. What is measured, what is
known to be slow and what comes next — 120 Hz everywhere, gestures 1:1 with the finger, a
faster boot, network, and installing `.ipa` apps from inside iOS — is in
**[ROADMAP-DUO.md](ROADMAP-DUO.md)**. Upstream's [known issues](KNOWN-ISSUES.md) apply as well.

### Building

As upstream: [docs/building.md](docs/building.md) (the GPU parts need the CI or a Mac). There are
no releases of this fork; build it yourself and sign it with your own key
([TRADEMARKS.md](TRADEMARKS.md)).

### Legal

This repository contains no Apple software: the app downloads the firmware directly from
Apple's servers onto your device. iOS, iPhone and Apple are trademarks of Apple Inc.; this
project is not affiliated with Apple, Samsung or the upstream iDroid authors. Licensed under
the [GNU GPL v3](LICENSE), as upstream.

---

## Русский

### Что это

[iDroid](https://github.com/tiann/iDroid) запускает настоящую, неизменённую iOS на Android прямо в
обычном приложении: нативно на процессоре телефона, без root, прошивки, эмуляции процессора и
гипервизора. Ядро Apple (XNU) заменяет небольшая программа `ikernel`, а графика Metal рисуется
через Vulkan на GPU телефона.

Оригинальный iDroid загружает прошивку iPhone 14. **iDroid Duo** вместо неё загружает прошивку
складного **iPhone Duo** (`iPhone19,4`, iOS 27.2.1, сборка 24B91034) и подгоняет её под
складной Android-телефон — чтобы iOS вела себя на Fold так же, как на Duo:

| Fold8 | Что видит iOS |
| --- | --- |
| Внешний экран | внешний дисплей Duo (1398 × 2034, 460 ppi) |
| Внутренний экран | внутренний дисплей Duo (1878 × 2670, 430 ppi), с двумя страницами рабочего стола |
| Сложить / разложить | датчик шарнира Duo; iOS переходит с одного дисплея на другой |
| Экран 120 Гц | iOS рисует 120 кадров в секунду (ProMotion) |

### Для какого телефона

**Samsung Galaxy Z Fold8** (SM-F971B), Snapdragon 8 Elite Gen 5 (SM8850), GPU **Adreno 840**,
One UI 9 / Android 17. Другие телефоны, которые поддерживает оригинальный iDroid, тоже могут
загрузить её, но дисплеи, шарнир и настройка сделаны под Fold8, и проверено только на нём.

### Что изменено в форке

Поверх оригинального iDroid (сейчас влит до **v0.6**):

- **Прошивка Duo**: приложение скачивает IPSW iPhone Duo с серверов Apple и готовит её
  (`tools/fwprep`) с деревом устройств и реестром IOKit от Duo.
- **Два дисплея и шарнир**: iOS знает про оба дисплея Duo, у каждого свой сенсор касаний;
  приложение следит за шарниром Fold и говорит iOS, какой дисплей включён.
- **Внутренний дисплей**: QuartzCore пропатчен, чтобы учитывать поворот дисплея (он лежит на
  боку) — картинка и касания идут правильно; цвет сообщается как sRGB, как у экрана Fold.
- **Инструкции A20**: у чипа Duo есть инструкции CSSC, которых нет у процессора Fold; они
  выполняются нативным кодом.
- **Плавность**: частота Adreno поднимается с первого касания жеста (простаивающий GPU
  разгоняется ~250 мс), SwiftUI рисуется на GPU, пустой сокет больше не крутит процессор.
- **Жесты**: свайп «Домой», который One UI забирает себе, передаётся в iOS.
- **Обои**: `tools/wallpaper` делает статичные обои для iOS из картинки.

### Состояние

В работе; цель — пользоваться каждый день как второй системой. Загружается до рабочего стола
на обоих экранах; работают рабочий стол, виджеты, Настройки, Пункт управления и Центр
уведомлений. Главный приоритет — плавность: на внешнем экране листание рабочего стола около
100 кадров в секунду (85 % кадров вовремя при 120 Гц), на внутреннем пока ниже. Что измерено,
что тормозит и что дальше — 120 Гц везде, жесты строго за пальцем, быстрая загрузка, сеть и
установка `.ipa` прямо из iOS — в **[ROADMAP-DUO.md](ROADMAP-DUO.md)**. Известные проблемы
оригинала ([KNOWN-ISSUES.md](KNOWN-ISSUES.md)) тоже действуют.

### Сборка

Как в оригинале: [docs/building.md](docs/building.md) (GPU-часть собирается в CI или на Mac).
Готовых релизов у форка нет — соберите сами и подпишите своим ключом ([TRADEMARKS.md](TRADEMARKS.md)).

### Правовое

В репозитории нет программ Apple: приложение скачивает прошивку прямо с серверов Apple на ваш
телефон. iOS, iPhone и Apple — товарные знаки Apple Inc.; проект не связан с Apple, Samsung или
авторами оригинального iDroid. Лицензия — [GNU GPL v3](LICENSE), как у оригинала.
