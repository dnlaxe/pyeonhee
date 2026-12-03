export const marketFilters = [
  "Furniture",
  "Appliances",
  "Electronics",
  "Home & Kitchen",
  "Clothing & Accessories",
  "Bikes & Vehicles",
  "Sports & Outdoors",
  "Books, Music & Hobbies",
  "Baby & Kids",
  "Other",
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
