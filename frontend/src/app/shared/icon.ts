import { Component, computed, input } from '@angular/core';

/**
 * Code points of the Phosphor icon font, bundled with the application. The
 * comment gives the Phosphor name of each icon.
 */
const ICON_GLYPHS = {
  plus: '\u{e3d4}', // plus
  minus: '\u{e32a}', // minus
  close: '\u{e4f6}', // x
  play: '\u{e3d0}', // play
  pause: '\u{e39e}', // pause
  trash: '\u{e4a6}', // trash
  chevronRight: '\u{e13a}', // caret-right
  chevronDown: '\u{e136}', // caret-down
  chevronLeft: '\u{e138}', // caret-left
  arrowLeft: '\u{e058}', // arrow-left
  more: '\u{e1fe}', // dots-three
  file: '\u{e230}', // file
  fileText: '\u{e23a}', // file-text
  fileZip: '\u{e958}', // file-zip
  fileImage: '\u{ea24}', // file-image
  fileCode: '\u{e914}', // file-code
  folder: '\u{e24a}', // folder
  folderPlus: '\u{e258}', // folder-plus
  folderOpen: '\u{e256}', // folder-open
  settings: '\u{e272}', // gear-six
  search: '\u{e30c}', // magnifying-glass
  filter: '\u{e268}', // funnel-simple
  check: '\u{e182}', // check
  up: '\u{e08e}', // arrow-up
  down: '\u{e03e}', // arrow-down
  right: '\u{e06c}', // arrow-right
  left: '\u{e058}', // arrow-left
  lineUp: '\u{e066}', // arrow-line-up
  sun: '\u{e472}', // sun
  moon: '\u{e330}', // moon
  monitor: '\u{e32e}', // monitor
  bell: '\u{e0ce}', // bell
  refresh: '\u{e036}', // arrow-clockwise
  reconnect: '\u{e094}', // arrows-clockwise
  command: '\u{e1c4}', // command
  history: '\u{e1a0}', // clock-counter-clockwise
  clock: '\u{e19a}', // clock
  edit: '\u{e3b4}', // pencil-simple
  copy: '\u{e1ca}', // copy
  external: '\u{e5de}', // arrow-square-out
  share: '\u{e408}', // share-network
  sidebar: '\u{ec24}', // sidebar-simple
  columns: '\u{e546}', // columns
  rows: '\u{e5a2}', // rows
  show: '\u{e220}', // eye
  hide: '\u{e224}', // eye-slash
  passed: '\u{e184}', // check-circle
  failed: '\u{e4f8}', // x-circle
  pending: '\u{e602}', // circle-dashed
  warning: '\u{e4e0}', // warning
  warningCircle: '\u{e4e2}', // warning-circle
  plug: '\u{e946}', // plug
  plugs: '\u{eb5a}', // plugs-connected
  star: '\u{e46a}', // star
  cloud: '\u{e1aa}', // cloud
  server: '\u{e2a0}', // hard-drives
  laptop: '\u{e586}', // laptop
  uploadSimple: '\u{e4c0}', // upload-simple
  downloadSimple: '\u{e20c}', // download-simple
  lock: '\u{e2fa}', // lock
  lockOpen: '\u{e306}', // lock-open
  link: '\u{e2e2}', // link
  lightning: '\u{e2de}', // lightning
  database: '\u{e1de}', // database
  info: '\u{e2ce}', // info
  hourglass: '\u{e2b2}', // hourglass
  shield: '\u{e40c}', // shield-check
  shieldWarning: '\u{e412}', // shield-warning
  key: '\u{e2d6}', // key
  terminal: '\u{eae8}', // terminal-window
  export: '\u{eaf0}', // export
  download: '\u{e20a}', // download
  upload: '\u{e4be}', // upload
  compare: '\u{e0a0}', // arrows-left-right
  globe: '\u{e288}', // globe
  sortAscending: '\u{e444}', // sort-ascending
  sortDescending: '\u{e446}', // sort-descending
  list: '\u{e2f0}', // list
  tray: '\u{e4aa}', // tray
  discard: '\u{e08a}', // arrow-u-up-left
  swap: '\u{e83c}', // swap
  prohibit: '\u{e3de}', // prohibit
  microphone: '\u{e326}', // microphone
  microphoneOff: '\u{e328}', // microphone-slash
  waveform: '\u{e802}', // waveform
  users: '\u{e4d6}', // users
  user: '\u{e4c2}', // user
  house: '\u{e2c2}', // house
  record: '\u{e3ee}', // record
  stop: '\u{e46c}', // stop
  tag: '\u{e478}', // tag
  sparkle: '\u{e6a2}', // sparkle
  listBullets: '\u{e2f2}', // list-bullets
  pulse: '\u{e000}', // pulse
  notebook: '\u{e34e}', // notebook
  bookOpen: '\u{e0e6}', // book-open
  calendar: '\u{e108}', // calendar
  article: '\u{e0a8}', // article
  robot: '\u{e762}', // robot
  brain: '\u{e74e}', // brain
  timer: '\u{e492}', // timer
  speaker: '\u{e44a}', // speaker-high
  pauseCircle: '\u{e3a0}', // pause-circle
  playCircle: '\u{e3d2}', // play-circle
  undo: '\u{e038}', // arrow-counter-clockwise
  sliders: '\u{e434}', // sliders-horizontal
  merge: '\u{e280}', // git-merge
  broom: '\u{ec54}', // broom
  notePencil: '\u{e34c}', // note-pencil
  keyboard: '\u{e2d8}', // keyboard
  hardDrive: '\u{e29e}', // hard-drive
  clipboard: '\u{e198}', // clipboard-text
  skipBack: '\u{e5a4}', // skip-back
  skipForward: '\u{e5a6}', // skip-forward
  checks: '\u{e53a}', // checks
  magnifyingPlus: '\u{e310}', // magnifying-glass-plus
  stack: '\u{e466}', // stack
  send: '\u{e398}', // paper-plane-tilt
  cookie: '\u{e6ca}', // cookie
  code: '\u{e1bc}', // code
  braces: '\u{e860}', // brackets-curly
  flask: '\u{e79e}', // flask
  listChecks: '\u{eadc}', // list-checks
  grip: '\u{eae2}', // dots-six-vertical
  redirect: '\u{e01a}', // arrow-bend-down-right
  plusCircle: '\u{e3d6}', // plus-circle
  save: '\u{e248}', // floppy-disk
  magicWand: '\u{e6b6}', // magic-wand
  signIn: '\u{e428}', // sign-in
  sort: '\u{e098}', // arrows-down-up
  variable: '\u{ebe4}', // function
  tree: '\u{e67c}', // tree-structure
  circle: '\u{e18a}', // circle
  target: '\u{e1d6}', // crosshair
  moreVertical: '\u{e208}', // dots-three-vertical
  updown: '\u{e140}', // caret-up-down
  fileUpload: '\u{e61e}', // file-arrow-up
  textAlign: '\u{e484}', // text-align-left
  graph: '\u{eb58}', // graph
  broadcast: '\u{e0f2}', // broadcast
} as const;

/** Name of an available icon. */
export type IconName = keyof typeof ICON_GLYPHS;

/** Whether a name read at runtime, from a plugin for instance, is an icon. */
export function isIconName(name: string): name is IconName {
  return Object.hasOwn(ICON_GLYPHS, name);
}

/** Draws an icon of the Phosphor font; it follows the text color. */
@Component({
  selector: 'app-icon',
  template: '{{ glyph() }}',
  host: { 'aria-hidden': 'true', '[style.font-size.px]': 'size()' },
  styles: `
    :host {
      display: inline-flex;
      flex: none;
      align-items: center;
      justify-content: center;
      font-family: 'Phosphor';
      font-style: normal;
      font-weight: normal;
      line-height: 1;
      speak: never;
      -webkit-font-smoothing: antialiased;
    }
  `,
})
export class Icon {
  readonly name = input.required<IconName>();
  readonly size = input(16);
  protected readonly glyph = computed(() => ICON_GLYPHS[this.name()]);
}
