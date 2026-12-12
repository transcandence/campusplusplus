import type { Metadata } from "next";

import LegalPage from "@/components/legal/legal-page";
import styles from "@/components/legal/legal-page.module.css";

export const metadata: Metadata = {
  title: "Terms of Service | Campus++",
  description: "Rules and terms for using the Campus++ portal.",
};

export default function TermsOfServicePage() {
  return (
    <LegalPage title="Terms of Service" lastUpdated="December 3, 2026">
      <section>
        <h2 className={styles.sectionTitle}>
          1. Accounts & Eligibility
        </h2>
        <p className={styles.paragraph}>
          Campus++ is intended for authorized students, residents, and campus
          staff. You are responsible for keeping your login credentials
          confidential and your profile information accurate.
        </p>
      </section>

      <section>
        <h2 className={styles.sectionTitle}>
          2. Campus Services
        </h2>
        <p className={styles.paragraph}>
          Room cleaning and housing requests submitted through Campus++ 
          are subject to staff availability, active residence status, 
          and applicable campus policies. Submitting a request does not guarantee immediate service or approval.
        </p>
      </section>

      <section>
        <h2 className={styles.sectionTitle}>
          3. Acceptable Use
        </h2>
        <p className={styles.paragraph}>
          You agree Not to:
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
          these terms or compromise platform and residence security.
        </p>
      </section>
    </LegalPage>
  );
}
