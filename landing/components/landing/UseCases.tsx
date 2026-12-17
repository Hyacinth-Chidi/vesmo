const USES = [
  { title: "Sign up without your personal number", text: "Keep your real number off another app's database." },
  { title: "Run a second account", text: "A separate WhatsApp or Telegram for work or a side business." },
  { title: "Test your own app's sign-up", text: "Developers check SMS verification with real numbers." },
  { title: "Sell online privately", text: "List on marketplaces without handing out your number." },
];

/** "What people use Vesmo for": four everyday uses. */
export function UseCases() {
  return (
    <section className="sec lu" aria-labelledby="lu-title">
      <h2 id="lu-title">What people use Vesmo for</h2>
      <ul className="lu-list">
        {USES.map((u) => (
          <li key={u.title}>
            <h3>{u.title}</h3>
            <p>{u.text}</p>
          </li>
        ))}
      </ul>
    </section>
  );
}

export default UseCases;
