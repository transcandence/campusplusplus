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
      .email("Enter a valid email address")
      .max(254, "Email must be at most 254 characters")
      .or(z.literal(""))
      .optional(),

    phone: z
      .string()
      .trim()
      .max(30, "Phone number must be at most 30 characters")
      .optional(),

    password: z
      .string()
      .min(8, "Password must be at least 8 characters")
      .max(72, "Password must be at most 72 characters"),

    confirmPassword: z.string(),

    userType: z.enum(["student", "worker", "guest"]),

    gender: z.enum(["male", "female", "other"]).optional(),

    subtypeAttributes: z.record(z.string(), z.unknown()).optional(),
  })
  .refine(
    (data) => Boolean(data.email) || Boolean(data.phone?.trim()),
    {
      message: "Provide at least an email address or phone number",
      path: ["email"],
    },
  )
  .refine((data) => data.password === data.confirmPassword, {
    message: "Passwords do not match",
    path: ["confirmPassword"],
  });

export type RegisterFormValues = z.infer<typeof registerSchema>;
