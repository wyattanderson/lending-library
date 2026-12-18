export const availability = {
  AVAILABLE: { status: "Available", tone: "green" },
  ON_LOAN: { status: "On loan", tone: "amber" },
  UNDER_MAINTENANCE: { status: "Under maintenance", tone: "red" },
  "%future added value": { status: "Unknown", tone: "amber" },
} as const;

export const availabilityFilters = [
  "AVAILABLE",
  "ON_LOAN",
  "UNDER_MAINTENANCE",
] as const;

export type EquipmentFilters = {
  q?: string;
  categoryId?: string;
  availability?: (typeof availabilityFilters)[number];
};

export function equipmentFilters(
  search: Record<string, unknown>,
): EquipmentFilters {
  return {
    q: typeof search.q === "string" ? search.q : undefined,
    categoryId:
      (typeof search.categoryId === "string" && search.categoryId) || undefined,
    availability: availabilityFilters.find(
      (value) => value === search.availability,
    ),
  };
}
