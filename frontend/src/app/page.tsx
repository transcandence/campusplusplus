import AuthHeader from "@/components/auth/login-header/auth-header";
import AuthFooter from "@/components/auth/page-footer/auth-footer";
import HomeHero from "@/components/home/home-hero";
import StorySlider from "@/components/home/story-slider";
import HousingSlide from "@/components/home/housing-slide";
import OurStorySlide from "@/components/home/our-story-slide";
import styles from "./page.module.css";

const SLIDES = [
  { id: "housing", label: "Housing & Facilities", content: <HousingSlide /> },
  { id: "our-story", label: "Our Story", content: <OurStorySlide /> },
];

export default function HomePage() {
  return (
    <div className={styles.page}>
      <AuthHeader variant="overlay" />

      <main>
        <HomeHero />
        <StorySlider slides={SLIDES} />
      </main>

      <AuthFooter />
    </div>
  );
}