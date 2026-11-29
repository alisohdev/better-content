import { Link } from "@/i18n/navigation";
import { useTranslations } from "next-intl";

import { AuthForm } from "./auth-form";

export function AuthScreen() {
  const t = useTranslations("Auth");

  return (
    <main className="mx-auto grid min-h-screen w-full max-w-[1360px] grid-cols-1 gap-10 px-5 py-6 sm:px-8 sm:py-8 lg:grid-cols-[0.9fr_1.1fr] lg:items-center lg:gap-16">
      <section className="self-start lg:self-center">
        <header className="flex items-center justify-between gap-4 border-b border-border pb-5">
          <Link
            className="text-sm font-semibold tracking-[0.14em] text-foreground uppercase focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
            href="/"
          >
            Better Content
          </Link>
        </header>

        <div className="pt-12 sm:pt-16">
          <p className="text-sm font-medium tracking-wide text-muted-foreground">{t("eyebrow")}</p>
          <h1 className="mt-4 max-w-md text-balance text-4xl font-semibold tracking-tight text-foreground sm:text-5xl">
            {t("signInTitle")}
          </h1>
          <p className="mt-5 max-w-md text-pretty leading-7 text-muted-foreground">
            {t("signInDescription")}
          </p>
        </div>
      </section>

      <section
        className="w-full rounded-2xl border border-border bg-card p-5 shadow-sm sm:p-8"
        aria-label={t("signInTitle")}
      >
        <AuthForm />
      </section>
    </main>
  );
}
