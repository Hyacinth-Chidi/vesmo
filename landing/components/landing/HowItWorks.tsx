const STEPS = [
  { title: "Choose the app and a country", text: "Prices show before you pay. Top up once with card, bank transfer or mobile money." },
  { title: "Use your virtual number", text: "Enter it where the app asks for a phone number to send the code." },
  { title: "Read the SMS code here", text: "It appears the moment the SMS arrives. If no code comes before the number expires, your vCredits come back." },
];

/** "How to receive SMS online" in three steps. */
export function HowItWorks() {
  return (
    <section id="how" className="sec hw" aria-labelledby="hw-title">
      <h2 id="hw-title">How to receive SMS online</h2>
      <ol className="hw-steps">
        {STEPS.map((s, i) => (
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
  );
}
