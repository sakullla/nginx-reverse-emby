// Vitest setup: the app loads locale bundles and the zh→en phrase dictionary
// lazily, but tests switch locales synchronously, so every bundle is
// registered up front here.
import zhCN from './locales/zh-CN.js'
import enUS from './locales/en-US.js'
import * as phraseDictionary from './phraseDictionary.js'
import { registerLocaleMessages } from './index.js'
import { registerPhraseDictionary } from './domTranslator.js'

registerLocaleMessages('zh-CN', zhCN)
registerLocaleMessages('en-US', enUS)
registerPhraseDictionary(phraseDictionary)
