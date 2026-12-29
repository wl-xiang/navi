// 卡片操作栏的响应式排布：根据卡片实际宽度（固定列数、侧栏收起、窗口缩放都会改变它）
// 选择图标按钮尺寸和访问次数展示形态，保证操作栏不溢出、访问次数不竖排换行。
// 宽度由 ResizeObserver 在运行时测量，不依赖容器查询（Chrome 84 不支持 @container）。

export type ActionDensity = 'roomy' | 'standard' | 'balanced' | 'compact'
export type CountMode = 'full' | 'bubble'
export type ActionButtons = 'all' | 'essential'

export interface CardActionsLayout {
  density: ActionDensity
  countMode: CountMode
  buttons: ActionButtons
}

interface Tier {
  density: ActionDensity
  minWidth: number
  button: number
  gap: number
  padX: number
}

// 各档位尺寸与 workspace.css 中 .link-card.detail[data-action-density] 的取值保持一致。
const TIERS: Tier[] = [
  { density: 'roomy', minWidth: 432, button: 40, gap: 2, padX: 9 },
  { density: 'standard', minWidth: 390, button: 34, gap: 2, padX: 8 },
  { density: 'balanced', minWidth: 345, button: 30, gap: 2, padX: 8 },
]
const COMPACT: Tier = { density: 'compact', minWidth: 0, button: 28, gap: 0, padX: 4 }

// 与 CSS 对应的尺寸常量：详细视图最多 7 个图标按钮（拖动/测试/收藏/编辑/复制/删除/更多），
// 外加 spacer 和访问次数，共 9 个 flex 子项、8 个间隙；两侧各 1px 边框。
const ACTION_BUTTONS = 7
const CARD_BORDER = 2
const COUNT_FONT_SIZE = 12
const COUNT_LABEL_WIDTH = 3 * COUNT_FONT_SIZE // 「次打开」三个中文字符
const COUNT_LABEL_GAP = 3
const COUNT_PAD_X = 7
const COUNT_MIN_WIDTH = 24
const COUNT_SAFETY = 4
// 12px 数字在系统字体下约 6.5~7px/位，这里按 7.5px 留余量，避免不同字体下低估。
const COUNT_DIGIT_WIDTH = 7.5

export function countChipWidth(count: number, mode: CountMode): number {
  const digits = String(Math.max(0, Math.trunc(count))).length
  const digitsWidth = digits * COUNT_DIGIT_WIDTH
  if (mode === 'bubble') return Math.max(COUNT_MIN_WIDTH, COUNT_PAD_X * 2 + digitsWidth + COUNT_SAFETY)
  return Math.max(COUNT_MIN_WIDTH, COUNT_PAD_X * 2 + COUNT_LABEL_GAP + COUNT_LABEL_WIDTH + digitsWidth + COUNT_SAFETY)
}

function requiredWidth(tier: Tier, buttons: number, hasCount: boolean, countWidth: number): number {
  // buttons + spacer (+ count) 的 flex 子项之间间隙数：有次数时 buttons+2 项 => buttons+1 个间隙。
  const gaps = hasCount ? buttons + 1 : buttons
  const count = hasCount ? countWidth : 0
  return buttons * tier.button + gaps * tier.gap + tier.padX * 2 + CARD_BORDER + count
}

export function cardActionsLayout(width: number, clickCount: number): CardActionsLayout {
  const tier = TIERS.find(item => width >= item.minWidth) ?? COMPACT
  const hasCount = clickCount > 0
  if (!hasCount) {
    const needed = requiredWidth(tier, ACTION_BUTTONS, false, 0)
    return { density: tier.density, countMode: 'full', buttons: width >= needed ? 'all' : 'essential' }
  }
  const bubbleWidth = countChipWidth(clickCount, 'bubble')
  // 紧凑档（卡片较窄）统一只显示数字气泡，保证同一行卡片外观一致；较宽档位优先显示完整文字，
  // 仅当次数位数特别多、完整文字确实放不下时才退回数字气泡。
  if (tier.density !== 'compact') {
    const fullWidth = countChipWidth(clickCount, 'full')
    if (width >= requiredWidth(tier, ACTION_BUTTONS, true, fullWidth)) {
      return { density: tier.density, countMode: 'full', buttons: 'all' }
    }
  }
  if (width >= requiredWidth(tier, ACTION_BUTTONS, true, bubbleWidth)) {
    return { density: tier.density, countMode: 'bubble', buttons: 'all' }
  }
  // 连数字气泡都放不下时，把次要操作收进更多菜单，只保留拖动、编辑/添加、更多三个按钮。
  return { density: tier.density, countMode: 'bubble', buttons: 'essential' }
}