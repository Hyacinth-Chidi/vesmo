import AppLogo from "@/components/AppLogo";
import { CheapestCountry, LivePrice } from "@/components/LivePrice";
import { APP_CONTENT, type AppContent } from "@/content/apps";
import { digits } from "@/lib/api";
import type { AppPage, FrameBuild, SiteIndex } from "@/lib/catalog";
import { BuyRows } from "./BuyRows";
import { ALSO, AlsoPopular, SeoFaq, SeoHero, SeoPage } from "./parts";

/** How many countries the phone list shows before "See all". */
const CHEAPEST = 6;

/** Text for an app without hand-written content in content/apps.ts. */
export function appTemplate(name: string): AppContent {
  return {
    intro: [
      `Get a virtual number for ${name} and receive the SMS verification code online, without giving out your own phone number.`,
      `Pick a country, enter the number in ${name}, and the code shows up on Vesmo. If no code comes, your vCredits come back.`,
    ],
    faq: [
      {
        q: `Will ${name} accept a virtual number?`,
        a: `Usually, yes. Some apps sometimes refuse numbers they recognise as virtual. If ${name} refuses the number before a code arrives, choose "Number already used" and your vCredits come back.`,
      },
      {
        q: "Can I keep the number after verifying?",
        a: `No. Each number is for one sign-up and expires soon after. Add your own email or another way to sign in to your ${name} account.`,
      },
      {
        q: "Which country should I choose?",
        a: "Any country in the list can work. Prices and stock differ by country, and the list starts with the cheapest. If no code comes before the number expires, your vCredits go back to your balance automatically.",
      },
    ],
  };
}

export function appContent(page: AppPage): AppContent {
  return APP_CONTENT[page.apiSlug] ?? appTemplate(page.name);
}

export function appDescription(page: AppPage): string {
  const n = page.countries.length;
  return `Get a ${page.name} virtual number from V ${digits(page.from)} in ${digits(n)} ${n === 1 ? "country" : "countries"}. Receive the SMS verification code online, and get your vCredits back if no code comes.`;
}

/** /virtual-number/{app}/: one app, its cheapest countries, how to verify it, and its questions. */
export function AppPageView({ page, index, build }: { page: AppPage; index: SiteIndex; build: FrameBuild }) {
  const content = appContent(page);
  const cheapest = page.countries[0];
  const n = page.countries.length;
  const also = index.apps.filter((a) => a.slug !== page.slug).slice(0, ALSO);
  const steps = [
    {
      title: "Pick a country",
      text: `Choose a country for your ${page.name} number. Prices are in vCredits, and the list starts with the cheapest.`,
    },
    {
      title: `Enter the number in ${page.name}`,
      text: `Copy the number into ${page.name} where it asks for your phone number, and ask for the code by SMS.`,
    },
    {
      title: "Copy the code",
      text: "The SMS code shows up on Vesmo. If no code comes before the number expires, your vCredits come back.",
    },
  ];

  return (
    <SeoPage
      build={build}
      open={{ app: page.apiSlug, name: page.name }}
      crumbs={[
        { name: "Virtual numbers", path: "/" },
        { name: page.name, path: `/virtual-number/${page.slug}/` },
      ]}
    >
      <SeoHero
        logo={<AppLogo slug={page.apiSlug} name={page.name} size={52} />}
        h1={`${page.name} virtual number`}
        lead={content.intro}
        label={`${page.name} in numbers`}
        figures={[
          {
            value: <LivePrice app={page.apiSlug} initial={page.from} />,
            label: (
              <>
                cheapest, <CheapestCountry app={page.apiSlug} initial={cheapest.name} />
              </>
            ),
          },
          { value: digits(n), label: n === 1 ? "country" : "countries" },
          { value: digits(page.stock), label: "numbers in stock" },
        ]}
      />

      <section className="sec vp-sec phone-only" aria-labelledby="vp-cheap">
        <h2 id="vp-cheap">Cheapest countries for {page.name}</h2>
        <BuyRows
          limit={CHEAPEST}
          more={`See all ${digits(n)} countries`}
          rows={page.countries.map((c) => ({
            key: c.apiSlug,
            service: page.apiSlug,
            country: c.apiSlug,
            name: c.name,
            credits: c.credits,
            flag: c.iso,
          }))}
        />
      </section>

      <section className="sec hw vp-sec" aria-labelledby="vp-how">
        <h2 id="vp-how">How to verify {page.name} with a virtual number</h2>
        <ol className="hw-steps vp-steps">
          {steps.map((s, i) => (
            <li key={s.title}>
              <span className="hw-n num" aria-hidden>
                {i + 1}
              </span>
              <div>
                <h3>{s.title}</h3>
                <p>{s.text}</p>
              </div>
            </li>
          ))}
        </ol>
      </section>

      <SeoFaq title={`${page.name} number questions`} faq={content.faq} />
      <AlsoPopular pages={also} />
    </SeoPage>
  );
}

export default AppPageView;
