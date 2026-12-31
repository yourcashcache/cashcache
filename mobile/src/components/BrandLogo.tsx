import React from 'react';
import Svg, { Path } from 'react-native-svg';

interface BrandLogoProps {
  size?: number;
}

export function BrandLogo({ size = 22 }: BrandLogoProps) {
  return (
    <Svg width={size} height={size} viewBox="0 0 64 64">
      <Path
        d="M49.56 16.44 A22 22 0 1 0 49.56 47.56"
        fill="none"
        stroke="#34d399"
        strokeWidth={6}
        strokeLinecap="butt"
      />
      <Path
        d="M42.63 23.37 A12.2 12.2 0 1 0 42.63 40.63"
        fill="none"
        stroke="#10b981"
        strokeWidth={6}
        strokeLinecap="butt"
      />
    </Svg>
  );
}
