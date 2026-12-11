export const forSaleCategories = [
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

export type ForSaleTag = (typeof forSaleCategories)[number];

export const serviceCategories = [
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

export type ServiceTag = (typeof serviceCategories)[number];
