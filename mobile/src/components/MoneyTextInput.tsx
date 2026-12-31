import React, { useMemo } from 'react';
import {
  StyleSheet,
  Text,
  TextInput,
  View,
  type StyleProp,
  type TextInputProps,
  type ViewStyle,
} from 'react-native';
import { formatMoneyInput } from '@cashcache/core';
import { tabularNums } from '@/theme';

export interface MoneyTextInputProps extends Omit<TextInputProps, 'value' | 'onChangeText'> {
  value: string;
  onChangeText: (formatted: string) => void;
  allowCents?: boolean;
  allowNegative?: boolean;
  prefix?: string;
  prefixColor?: string;
  containerStyle?: StyleProp<ViewStyle>;
}

export function MoneyTextInput({
  value,
  onChangeText,
  allowCents = true,
  allowNegative = false,
  prefix,
  prefixColor = '#94A3B8',
  containerStyle,
  style,
  ...rest
}: MoneyTextInputProps) {
  const displayValue = useMemo(
    () =>
      value
        ? formatMoneyInput(value, { allowCents, allowNegative })
        : '',
    [value, allowCents, allowNegative]
  );

  const handleChange = (text: string) => {
    const formatted = formatMoneyInput(text, { allowCents, allowNegative });
    onChangeText(formatted);
  };

  if (prefix) {
    return (
      <View style={[styles.wrap, containerStyle]}>
        <Text style={[styles.prefix, { color: prefixColor }]}>{prefix}</Text>
        <TextInput
          {...rest}
          value={displayValue}
          onChangeText={handleChange}
          keyboardType={allowCents ? 'decimal-pad' : 'number-pad'}
          autoCorrect={false}
          autoCapitalize="none"
          style={[styles.inputWithPrefix, style, tabularNums]}
        />
      </View>
    );
  }

  return (
    <TextInput
      {...rest}
      value={displayValue}
      onChangeText={handleChange}
      keyboardType={allowCents ? 'decimal-pad' : 'number-pad'}
      autoCorrect={false}
      autoCapitalize="none"
      style={[style, tabularNums]}
    />
  );
}

const styles = StyleSheet.create({
  wrap: {
    position: 'relative',
    justifyContent: 'center',
  },
  prefix: {
    position: 'absolute',
    left: 12,
    zIndex: 1,
    fontSize: 14,
    fontWeight: '500',
  },
  inputWithPrefix: {
    paddingLeft: 26,
  },
});
