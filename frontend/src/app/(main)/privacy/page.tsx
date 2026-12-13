import type { Metadata } from "next";

import LegalPage from "@/components/legal/legal-page";
import styles from "@/components/legal/legal-page.module.css";

export const metadata: Metadata = {
  title: "Privacy Policy | Campus++",
  description: "How Campus++ collects, uses, and protects your data.",
};

export default function PrivacyPolicyPage() {
  return (
    <LegalPage title="Privacy Policy" lastUpdated="December 13, 2026">
      <section>
        <h2 className={styles.sectionTitle}>
          1. Data We Collect
        </h2>
        <p className={styles.paragraph}>
          Campus++ collects information such as your full name, email address,
        campus, affiliation, and account details. Your phone number and gender
        may also be collected if provided. When you use our services, we process
        information related to your accommodation, housing assignments, and
        room-cleaning requests.
        </p>
      </section>

      <section>
        <h2 className={styles.sectionTitle}>
          2. How We Use It
        </h2>
        <p className={styles.paragraph}>
          Your information is used to create and manage your account, verify your
          identity, and protect access to the platform. It also helps us manage
          accommodation assignments, organize room-cleaning services, and
          communicate important account or service updates.
        </p>
      </section>

      <section>
        <h2 className={styles.sectionTitle}>
          3. Who Can Access Your Information
        </h2>
        <p className={styles.paragraph}>
          Your information may be accessed by authorized administrators,
          housing staff, and cleaning staff when necessary to manage
          campus services. Access is limited according to each user's
          responsibilities.
        </p>
      </section>

      <section>
          <h2 className={styles.sectionTitle}>
            4. Cookies and Browser Storage
          </h2>
          <p className={styles.paragraph}>
            Campus++ uses browser storage to remember preferences such as
            your theme. It also uses an authentication cookie to help keep
            your account signed in.
          </p>
      </section>

      <section>
        <h2 className={styles.sectionTitle}>
          5. Security & Storage
        </h2>
        <p className={styles.paragraph}>
          We take measures to protect your personal information and account.
          Passwords are hashed before being stored, and authentication
          mechanisms help protect access to the platform. However, no online
          system can guarantee complete security.
        </p>
      </section>

      <section>
        <h2 className={styles.sectionTitle}>
          6. Your Rights
        </h2>
        <p className={styles.paragraph}>
          You can view and update certain personal details through your profile
          page. If you have questions about your personal information or wish
          to request access to or deletion of your data, please contact the
          campus administration.
        </p>
      </section>

      <section>
        <h2 className={styles.sectionTitle}>
          7. Changes to This Policy
        </h2>
        <p className={styles.paragraph}>
          We may update this Privacy Policy as Campus++ evolves.
          Any important changes will be communicated through the platform.
        </p>
      </section>
    </LegalPage>
  );
}
