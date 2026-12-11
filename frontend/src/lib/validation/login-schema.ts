import { z } from "zod";

export const loginSchema = z.object({
  identifier: z
    .string()
    .trim()
    .min(1, "Please enter your email")
    .email("Please enter a valid email address"),

  password: z
    .string()
    .min(8, "Please enter your password or check its lenght must contain at least 8 characters"),
});

export type LoginFormValues = z.infer<typeof loginSchema>;