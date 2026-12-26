import CountryFlag from "@/components/CountryFlag";
import { LivePrice } from "@/components/LivePrice";
import { digits } from "@/lib/api";
import type { CountryPage, FrameBuild, SiteIndex } from "@/lib/catalog";
import { shortName } from "@/lib/seo";
import { BuyRows } from "./BuyRows";
import { ALSO, AlsoPopular, SeoFaq, SeoHero, SeoPage, type Faq } from "./parts";

/** How many apps the list shows before "See all". */
const APPS = 12;

const REFUND = "If no code comes before the number expires, your vCredits go back to your balance automatically.";

export function countryFaq(page: CountryPage): Faq {
  const short = shortName(page.name);
  return [
    {
      q: `Is a ${short} virtual number a real ${page.name} number?`,
      a: `Yes. It's a real ${page.name} mobile number starting with ${page.prefix}, used online for one sign-up. Its SMS codes show up on Vesmo, not on a phone.`,
    },
    {
      q: `Can I receive calls on a ${short} virtual number?`,
      a: "No. Vesmo numbers receive SMS verification codes only.",
    },
    {
      q: "How long do I have the number?",
      a: "A short time, usually 15 to 20 minutes, which is enough for one code. When you need another code, get a new number.",
    },
    { q: "What if the code never comes?", a: REFUND },
  ];
}

export function countryDescription(page: CountryPage): string {
  const n = page.apps.length;
  return `Get a ${page.name} virtual phone number (${page.prefix}) for ${digits(n)} ${n === 1 ? "app" : "apps"}, from V ${digits(page.from)}. Receive SMS verification codes online, and get your vCredits back if no code comes.`;
}

/** /virtual-number/{country}/: one country, the apps its numbers work with, and its questions. */
export function CountryPageView({ page, index, build }: { page: CountryPage; index: SiteIndex; build: FrameBuild }) {
  const short = shortName(page.name);
  const n = page.apps.length;
  const also = index.countries
    .filter((c) => c.slug !== page.slug)
    .sort((a, b) => b.stock - a.stock || a.name.localeCompare(b.name))
    .slice(0, ALSO);

  return (
    <SeoPage
      build={build}
      open={{ country: page.apiSlug, name: page.name }}
      crumbs={[
        { name: "Virtual numbers", path: "/" },
        { name: page.name, path: `/virtual-number/${page.slug}/` },
      ]}
    >
      <SeoHero
        logo={<CountryFlag iso={page.iso} size={48} />}
        h1={`${short} virtual phone number`}
        lead={[
          `Get a ${short} virtual phone number (${page.prefix}) and receive SMS verification codes online.`,
          <>
            {short} numbers work with {digits(n)} {n === 1 ? "app" : "apps"} on Vesmo, from <LivePrice country={page.apiSlug} initial={page.from} />. Each number is
            for one sign-up, and if no code comes, your vCredits come back.
          </>,
        ]}
        label={`${short} numbers in figures`}
        figures={[
          { value: page.prefix, label: "country code" },
          { value: <LivePrice country={page.apiSlug} initial={page.from} />, label: "cheapest" },
          { value: digits(page.stock), label: "numbers in stock" },
        ]}
      />

      <section className="sec vp-sec phone-only" aria-labelledby="vp-apps">
        <h2 id="vp-apps">Apps that work with {short} numbers</h2>
        <BuyRows
          limit={APPS}
          more={`See all ${digits(n)} apps`}
          rows={page.apps.map((a) => ({
            key: a.apiSlug,
            service: a.apiSlug,
            country: page.apiSlug,
            name: a.name,
            credits: a.credits,
            logo: a.apiSlug,
          }))}
        />
      </section>

      <SeoFaq title={`${short} number questions`} faq={countryFaq(page)} />
      <AlsoPopular pages={also} />
    </SeoPage>
  );
}

export default CountryPageView;
