
import { z } from "zod";

export const registerSchema = z
  .object({
    fullName: z
      .string()
      .trim()
      .min(1, "Full name is required")
      .max(150, "Full name must be at most 150 characters"),

    email: z
      .string()
      .trim()
      .min(1, "Email is required")
      .email("Enter a valid email address")
      .max(254, "Email must be at most 254 characters"),

    phone: z.preprocess(
      (value) =>
        typeof value === "string" && value.trim() === ""
          ? undefined
          : value,
      z.string().trim().max(30, "Phone number must be at most 30 characters").optional(),
    ),

    password: z
      .string()
      .min(8, "Password must be at least 8 characters")
      .max(72, "Password must be at most 72 characters"),

    confirmPassword: z.string(),

    userType: z.enum(["student", "worker"]),

    gender: z.preprocess(
      (value) => value === "" ? undefined : value,
      z.enum(["male", "female", "other"]).optional(),
    ),

    affiliation: z.preprocess(
      (value) => value === "" ? undefined : value,
      z.enum([
        "1337",
        "ABS",
        "FGSES",
        "SHBM",
        "SAS",
        "CC",
        "AEM",
        "um6p",
      ]).optional(),
    ),
  })
  .refine((data) => data.password === data.confirmPassword, {
    message: "Passwords do not match",
    path: ["confirmPassword"],
  });

export type RegisterFormValues = z.infer<typeof registerSchema>;
