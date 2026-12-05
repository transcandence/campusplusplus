import { z } from "zod";

export const USER_ROLES = [
  { id: "student", name: "Student" },
  { id: "staff", name: "Staff" },
  { id: "admin", name: "Admin" },
  { id: "guest", name: "Guest" },
  { id: "worker", name: "Worker" },
];

export const USER_STATUSES = [
  { id: "active", name: "Active" },
  { id: "suspended", name: "Suspended" },
  { id: "pending_verification", name: "Pending verification" },
];

export const WORKER_ROLES = [
  { id: "housing_manager", name: "Housing manager" },
  { id: "housekeeper_supervisor", name: "Housekeeper supervisor" },
  { id: "housekeeper_operator", name: "Housekeeper operator" },
];

export const CAMPUSES = [
  { id: "rabat", name: "Rabat" },
  { id: "benguerir", name: "Benguerir" },
  { id: "laayoune", name: "Laayoune" },
];

export const AFFILIATIONS = [
  { id: "1337", name: "1337" },
  { id: "ABS", name: "ABS" },
  { id: "FGSES", name: "FGSES" },
  { id: "SHBM", name: "SHBM" },
  { id: "SAS", name: "SAS" },
  { id: "CC", name: "CC" },
  { id: "AEM", name: "AEM" },
  { id: "um6p", name: "UM6P" },
];

export const GENDERS = [
  { id: "male", name: "Male" },
  { id: "female", name: "Female" },
  { id: "other", name: "Other" },
];

// Include an empty choice so an admin can clear a nullable gender.
export const GENDERS_WITH_EMPTY = [{ id: "", name: "None" }, ...GENDERS];

const roleEnum = z.enum(["student", "staff", "admin", "guest", "worker"]);
const statusEnum = z.enum(["pending_verification", "active", "suspended"]);
const affiliationEnum = z.enum([
  "1337",
  "ABS",
  "FGSES",
  "SHBM",
  "SAS",
  "CC",
  "AEM",
  "um6p",
]);
const genderEnum = z.enum(["male", "female", "other"]);
const workerRoleEnum = z.enum([
  "housing_manager",
  "housekeeper_supervisor",
  "housekeeper_operator",
]);

function checkWorkerRole(
  values: { role?: string; workerRole?: string | null },
  ctx: z.RefinementCtx,
) {
  if (values.role === "worker" && !values.workerRole) {
    ctx.addIssue({
      code: "custom",
      path: ["workerRole"],
      message: "Required when the role is worker",
    });
  }
  if (values.role && values.role !== "worker" && values.workerRole) {
    ctx.addIssue({
      code: "custom",
      path: ["workerRole"],
      message: "Only allowed when the role is worker",
    });
  }
}

export const createUserSchema = z
  .object({
    fullName: z.string().trim().min(1, "Full name is required").max(150),
    email: z.string().trim().email("Enter a valid email address").max(254),
    password: z.string().min(8, "At least 8 characters").max(72),
    phone: z.string().trim().max(20).optional(),
    gender: genderEnum.optional(),
    affiliation: affiliationEnum.optional(),
    campus: z.string().optional(),
    role: roleEnum,
    workerRole: workerRoleEnum.optional(),
    status: statusEnum.optional(),
  })
  .superRefine(checkWorkerRole);

export const updateUserSchema = z
  .object({
    firstName: z.string().trim().min(1, "First name is required").max(30),
    lastName: z.string().trim().min(1, "Last name is required").max(30),
    email: z.string().trim().email("Enter a valid email address").max(254),
    phone: z.string().trim().max(20).nullable().optional(),
    gender: z.union([genderEnum, z.literal("")]).nullable().optional(),
    affiliation: affiliationEnum.optional(),
    campus: z.string().optional(),
    role: roleEnum,
    workerRole: workerRoleEnum.nullable().optional(),
    status: statusEnum,
  })
  .superRefine(checkWorkerRole);

/**
 * Adapts a zod schema to ra-core's form `validate` prop, which expects a
 * function returning `{ [field]: message }`.
 */
export function zodValidate(schema: z.ZodType) {
  return (values: unknown): Record<string, string> => {
    const result = schema.safeParse(values);

    if (result.success) {
      return {};
    }

    const errors: Record<string, string> = {};

    for (const issue of result.error.issues) {
      const field = issue.path[0];
      if (typeof field === "string" && !errors[field]) {
        errors[field] = issue.message;
      }
    }

    return errors;
  };
}
