import type { Metadata } from "next";

import LegalPage from "@/components/legal/legal-page";
import styles from "@/components/legal/legal-page.module.css";

export const metadata: Metadata = {
  title: "Terms of Service | Campus++",
  description: "Rules and terms for using the Campus++ portal.",
};

export default function TermsOfServicePage() {
  return (
    <LegalPage title="Terms of Service" lastUpdated="December 13, 2026">
      <section>
        <h2 className={styles.sectionTitle}>
          1. Accounts & Eligibility
        </h2>
        <p className={styles.paragraph}>
          Campus++ is intended for authorized students, residents, campus staff,
          and service operators. You are responsible for providing accurate
          information, keeping your login credentials confidential, and using
          your account responsibly. You must not share your account or allow
          others to access it.
        </p>
      </section>

      <section>
        <h2 className={styles.sectionTitle}>
          2. Campus Services
        </h2>
        <p className={styles.paragraph}>
          Housing assignments and room-cleaning services are managed according
          to campus policies, availability, and eligibility requirements.
          Submitting a request does not guarantee approval or immediate service.
        </p>
      </section>

      <section>
        <h2 className={styles.sectionTitle}>
          3. Acceptable Use
        </h2>
        <p className={styles.paragraph}>
          You agree not to:
        </p>
        <ul className={styles.paragraph}>
          <li>Misuse or disrupt the platform.</li>
          <li>Submit false or misleading requests.</li>
          <li>
            Impersonate other users or access accounts without authorization.
          </li>
          <li>
            Attempt to bypass authentication or role-based access controls.
          </li>
          <li>
            Interfere with the platform's security or normal operation.
          </li>
        </ul>
      </section>

      <section>
        <h2 className={styles.sectionTitle}>
          4. Suspension
        </h2>
        <p className={styles.paragraph}>
          Campus administration may suspend or restrict accounts that violate
          these terms, misuse the platform, or compromise the security of
          Campus++ or its users.
        </p>
      </section>
      <section>
        <h2 className={styles.sectionTitle}>
          5. Platform Availability
        </h2>
        <p className={styles.paragraph}>
          We work to keep Campus++ available and reliable, but temporary
          interruptions, maintenance, or technical issues may occur.
        </p>
      </section>
      <section>
        <h2 className={styles.sectionTitle}>
          6. Changes to These Terms
        </h2>
        <p className={styles.paragraph}>
          We may update these Terms of Service as Campus++ evolves.
          Important changes will be communicated through the platform.
        </p>
    </section>
    </LegalPage>
  );
}
