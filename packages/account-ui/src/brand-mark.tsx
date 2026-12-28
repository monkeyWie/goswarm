export function BrandMark({ size = 24 }: { size?: number }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 44 40"
      aria-hidden="true"
      fill="currentColor"
    >
      <path d="M1 24 12 5q1.5-2.6 4.6-2.6H23L9 26Q7.2 29 4 29H0zm7 12L26 5q1.5-2.6 4.6-2.6H37L19 33q-1.7 3-5 3zm14 0 16-27 3.2 5.5q1.2 2.3-.3 5L33 33q-1.8 3-5 3z" />
    </svg>
  );
}
