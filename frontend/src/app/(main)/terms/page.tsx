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
          1. Accounts &amp; Eligibility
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
          Room cleaning and housing requests submitted through Campus++ are
          subject to staff availability, active residence status, and campus
          policies.
        </p>
      </section>

      <section>
        <h2 className={styles.sectionTitle}>
          3. Acceptable Use
        </h2>
        <p className={styles.paragraph}>
          You agree not to abuse the platform, submit false requests,
          impersonate other users, or attempt to bypass authentication and
          role-based access controls.
        </p>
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
