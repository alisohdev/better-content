import { notFound, redirect } from "next/navigation";

import { isAppLocale } from "@/i18n/routing";

type SignUpPageProps = Readonly<{
  params: Promise<{ locale: string }>;
}>;

export default async function SignUpPage({ params }: SignUpPageProps) {
  const { locale } = await params;

  if (!isAppLocale(locale)) {
    notFound();
  }

  redirect(`/${locale}/sign-in`);
}
