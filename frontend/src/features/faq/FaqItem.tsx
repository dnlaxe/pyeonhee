import { richText } from "../../shared";
import type { Faq, FaqSection } from "./types";
import styles from "./FaqItem.module.css";

export function FaqItem({ faq, name }: {
  faq: Faq;
  name?: string;
}) {
  return (
    <details className={styles.item} name={name}>
      <summary className={styles.q}>{faq.question}</summary>
      <p className={styles.a}>{richText(faq.answer)}</p>
    </details>
  );
}

export function FaqList({ sections }: { sections: FaqSection[] }) {
  return (
    <div className={styles.list}>
      {sections.map((section) => (
        <section key={section.title} className={styles.section}>
          <h2 className={styles.heading}>{section.title}</h2>
          <div className={styles.grid}>
            {section.faqs.map((faq) => {
              const key = `${section.title}:${faq.question}`;
              return <FaqItem key={key} faq={faq} />;
            })}
          </div>
        </section>
      ))}
    </div>
  );
}
