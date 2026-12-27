import 'dart:typed_data';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:image_picker/image_picker.dart';

import '../../core/data.dart';
import '../../ui/controls.dart';
import '../../ui/line_icon.dart';
import '../../ui/sheet.dart';
import '../../ui/theme.dart';

/// Source from which the user selects a receipt photo.
enum PhotoSource {
  /// Capture a new photo with the device camera.
  camera,

  /// Pick an existing photo from the device gallery.
  gallery,
}

/// Abstracts device photo selection so tests can supply fake bytes.
abstract class PhotoPicker {
  /// Lets the user capture or pick one photo, scaled to at most 2000 px.
  Future<Uint8List?> pick(PhotoSource source);

  /// Recovers a photo if Android killed the activity while the camera was open.
  Future<Uint8List?> retrieveLost();
}

/// Default [PhotoPicker] backed by `image_picker`.
class ImagePhotoPicker implements PhotoPicker {
  /// Creates the picker.
  ImagePhotoPicker([ImagePicker? picker]) : _picker = picker ?? ImagePicker();

  final ImagePicker _picker;

  @override
  Future<Uint8List?> pick(PhotoSource source) async {
    final file = await _picker.pickImage(
      source: source == PhotoSource.camera ? ImageSource.camera : ImageSource.gallery,
      maxWidth: 2000,
      maxHeight: 2000,
      imageQuality: 85,
    );
    return file?.readAsBytes();
  }

  @override
  Future<Uint8List?> retrieveLost() async {
    final response = await _picker.retrieveLostData();
    if (response.isEmpty || response.file == null) return null;
    return response.file!.readAsBytes();
  }
}

/// Provides the receipt photo picker; overridden in widget tests.
final photoPickerProvider = Provider<PhotoPicker>((_) => ImagePhotoPicker());

/// Opens the bottom sheet to take or choose a receipt photo and shows the privacy notice.
Future<Uint8List?> askPhotoSource(BuildContext context, WidgetRef ref) async {
  final l = ref.read(l10nProvider);
  final source = await showSheet<PhotoSource>(
    context,
    title: l.t('receipt.send'),
    builder: (context) => Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        MainButton(l.t('receipt.take'), icon: LineIcon.camera, height: 50, onPressed: () => Navigator.pop(context, PhotoSource.camera)),
        const SizedBox(height: 10),
        MainButton(
          l.t('receipt.pick'),
          icon: LineIcon.image,
          kind: ButtonKind.soft,
          height: 50,
          onPressed: () => Navigator.pop(context, PhotoSource.gallery),
        ),
        const SizedBox(height: 12),
        Text(l.t('receipt.privacy'), style: Styles.small, textAlign: TextAlign.center),
      ],
    ),
  );
  if (source == null) return null;
  return ref.read(photoPickerProvider).pick(source);
}
