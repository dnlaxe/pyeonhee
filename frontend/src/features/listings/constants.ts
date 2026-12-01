export const marketFilters = [
  "Furniture",
  "Electronics",
  "Clothing",
  "Kitchen",
  "Books",
  "Sports",
  "Free",
  "Selling",
  "Wanted",
] as const;

export type MarketTag = (typeof marketFilters)[number];

export const serviceFilters = [
  "Visa & Legal",
  "Tax & Accounting",
  "Housing",
  "Mental Health",
  "Dental",
  "Medical",
  "Vets & Pets",
  "Hair & Barber",
  "Moving & Home",
  "Other",
] as const;

export type ServiceTag = (typeof serviceFilters)[number];
