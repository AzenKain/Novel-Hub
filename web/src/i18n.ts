import i18n from "i18next";
import httpBackend from "i18next-http-backend";
import { initReactI18next } from "react-i18next";
import { useSettingsStore } from "@/stores/settingsStore";
import { withBasePath } from "@/config/basePath";

const savedLanguage = useSettingsStore.getState().language || "en";

function syncDocumentLocale(lng?: string) {
  if (typeof document === "undefined" || !lng) return;
  document.documentElement.lang = lng;
  document.documentElement.dir = lng.toLowerCase().startsWith("ar")
    ? "rtl"
    : "ltr";
}

syncDocumentLocale(savedLanguage);

i18n
  .use(httpBackend)
  .use(initReactI18next)
  .init({
    lng: savedLanguage,
    fallbackLng: "en",
    load: "currentOnly",
    debug: false,
    interpolation: {
      escapeValue: false,
    },
    backend: {
      loadPath: withBasePath(`/locales/{{lng}}.json`),
    },
  });

i18n.on("languageChanged", syncDocumentLocale);

export default i18n;
