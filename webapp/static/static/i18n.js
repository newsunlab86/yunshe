class I18n {
    constructor() {
        this.locale = this.getBrowserLocale()
        this.messages = {}
        this.fallbackLocale = 'zh-CN'
    }

    getBrowserLocale() {
        const browserLang = navigator.language || navigator.userLanguage
        const supportedLocales = ['zh-CN', 'en-US', 'ja-JP', 'ko-KR']
        
        const storedLocale = localStorage.getItem('app_locale')
        if (storedLocale && supportedLocales.includes(storedLocale)) {
            return storedLocale
        }

        for (const locale of supportedLocales) {
            if (browserLang.startsWith(locale.split('-')[0])) {
                return locale
            }
        }
        
        return this.fallbackLocale
    }

    async loadLocale(locale) {
        try {
            const response = await fetch(`/static/i18n/${locale}.json`)
            if (!response.ok) {
                throw new Error(`Failed to load locale: ${locale}`)
            }
            this.messages[locale] = await response.json()
            this.locale = locale
            localStorage.setItem('app_locale', locale)
            document.documentElement.lang = locale
        } catch (error) {
            console.error('Failed to load locale:', error)
            if (locale !== this.fallbackLocale) {
                await this.loadLocale(this.fallbackLocale)
            }
        }
    }

    t(key, params = {}) {
        const keys = key.split('.')
        let message = this.messages[this.locale]
        
        for (const k of keys) {
            if (message && typeof message === 'object') {
                message = message[k]
            } else {
                message = null
                break
            }
        }

        if (message === null && this.locale !== this.fallbackLocale) {
            let fallbackMsg = this.messages[this.fallbackLocale]
            for (const k of keys) {
                if (fallbackMsg && typeof fallbackMsg === 'object') {
                    fallbackMsg = fallbackMsg[k]
                } else {
                    fallbackMsg = null
                    break
                }
            }
            message = fallbackMsg
        }

        if (message === null) {
            return key
        }

        if (typeof message === 'string') {
            for (const [paramKey, paramValue] of Object.entries(params)) {
                message = message.replace(new RegExp(`\\{\\{${paramKey}\\}\\}`, 'g'), paramValue)
            }
        }

        return message
    }

    async setLocale(locale) {
        await this.loadLocale(locale)
        const event = new CustomEvent('localeChange', { detail: { locale } })
        document.dispatchEvent(event)
    }

    getLocale() {
        return this.locale
    }

    getSupportedLocales() {
        return ['zh-CN', 'en-US', 'ja-JP', 'ko-KR']
    }

    getLocaleName(locale) {
        const names = {
            'zh-CN': '简体中文',
            'en-US': 'English',
        }
        return names[locale] || locale
    }
}

const i18n = new I18n()

export { i18n }